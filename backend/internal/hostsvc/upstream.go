package hostsvc

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"npm/internal/access"
	"npm/internal/database"
	"npm/internal/errs"
	"npm/internal/model"
	"npm/internal/nginx"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Serialize upstream mutations with proxy host changes so that a service
// cannot be deleted while a host is being attached to it.
var upstreamMutation sync.Mutex

const (
	colUpstreamServiceID = "upstream_service_id"
	unknownUpstream      = "Unknown upstream service"
)

func assertProxyTarget(a *access.Access, in ProxyInput, locs []map[string]any, current *model.ProxyHost) (*string, error) {
	var oldID *string
	var oldLocs []map[string]any
	var advanced string
	if current != nil {
		oldID = current.UpstreamServiceID
		oldLocs = existingLocationMaps(current.Locations)
		advanced = current.AdvancedConfig
	}
	id := oldID
	if in.UpstreamService.Set {
		id = in.UpstreamService.ID
	}
	if strOr(id, "") != strOr(oldID, "") || (id == nil) != (oldID == nil) {
		if !a.IsAdmin() {
			return nil, errs.Permission(nil)
		}
		if id == nil && (in.ForwardScheme == nil || in.ForwardHost == nil || in.ForwardPort == nil) {
			return nil, errs.Validation("Provide the scheme, host and port when switching to a single backend")
		}
	}
	if locs == nil {
		locs = oldLocs
	}
	if in.AdvancedConfig != nil {
		advanced = *in.AdvancedConfig
	}
	ids := map[string]bool{}
	if id != nil {
		ids[*id] = true
	}
	defaultLocation, err := upstreamLocationRefs(a, locs, oldLocs, ids)
	if err != nil {
		return nil, err
	}
	if (id != nil || defaultLocation) && nginx.AdvancedConfigHasDefaultLocation(advanced) {
		return nil, errs.Validation("Remove the Advanced location / before using an upstream service or a custom location for /")
	}
	return id, ensureUpstreamsExist(ids)
}

func upstreamLocationRefs(a *access.Access, locs, oldLocs []map[string]any, ids map[string]bool) (bool, error) {
	previous := map[string]string{}
	for _, loc := range oldLocs {
		path, _ := loc["path"].(string)
		old, _ := loc[colUpstreamServiceID].(string)
		previous[path] = old
	}
	defaultLocation := false
	for _, loc := range locs {
		path, _ := loc["path"].(string)
		defaultLocation = defaultLocation || nginx.IsDefaultProxyLocation(path)
		ref, ok := loc[colUpstreamServiceID].(string)
		if loc[colUpstreamServiceID] != nil && (!ok || ref == "") {
			return false, errs.Validation(unknownUpstream)
		}
		if ref != previous[path] && !a.IsAdmin() {
			return false, errs.Permission(nil)
		}
		if ref != "" {
			ids[ref] = true
		}
	}
	return defaultLocation, nil
}

func ensureUpstreamsExist(ids map[string]bool) error {
	if len(ids) == 0 {
		return nil
	}
	keys := make([]string, 0, len(ids))
	for key := range ids {
		if _, err := nginx.UpstreamName(key); err != nil {
			return errs.Validation(unknownUpstream)
		}
		keys = append(keys, key)
	}
	var count int64
	if err := database.DB().Model(&model.UpstreamService{}).Where("id IN ?", keys).Count(&count).Error; err != nil {
		return errs.Internal("check upstream service references", err)
	}
	if count != int64(len(ids)) {
		return errs.Validation(unknownUpstream)
	}
	return nil
}

// ListUpstreamServices returns services ordered by name and stable ID.
func ListUpstreamServices(a *access.Access) ([]model.UpstreamService, error) {
	if !a.IsAdmin() {
		return nil, errs.Permission(nil)
	}
	var rows []model.UpstreamService
	if err := database.DB().Order("name ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, errs.Internal("list upstream services", err)
	}
	return emptySlice(rows), nil
}

func newUpstreamID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", errs.Internal("generate upstream service ID", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

// SaveUpstreamService uses a stable, caller-supplied ID for PUT (including
// creation), preserving NPM-Sync's v2 contract. POST generates a fresh UUID.
func SaveUpstreamService(a *access.Access, service model.UpstreamService) (*model.UpstreamService, error) {
	if !a.IsAdmin() {
		return nil, errs.Permission(nil)
	}
	upstreamMutation.Lock()
	defer upstreamMutation.Unlock()
	if service.ID == "" {
		id, err := newUpstreamID()
		if err != nil {
			return nil, err
		}
		service.ID = id
	}
	if service.RetryOn == nil {
		return nil, errs.Validation("retry_on is required")
	}
	config, err := nginx.RenderUpstream(service)
	if err != nil {
		return nil, err
	}
	err = applyUpstreamConfig(service.ID, &config, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, UpdateAll: true}).Create(&service).Error
	})
	if err != nil {
		return nil, err
	}
	return &service, nil
}

// DeleteUpstreamService refuses to remove any service still in use.
func DeleteUpstreamService(a *access.Access, id string) error {
	if !a.IsAdmin() {
		return errs.Permission(nil)
	}
	upstreamMutation.Lock()
	defer upstreamMutation.Unlock()
	if _, err := nginx.UpstreamName(id); err != nil {
		return errs.NotFound("")
	}
	return applyUpstreamConfig(id, nil, func(tx *gorm.DB) error {
		var service model.UpstreamService
		if err := tx.First(&service, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errs.NotFound("")
			}
			return err
		}
		var hosts []model.ProxyHost
		if err := tx.Select(colUpstreamServiceID, "locations").Where("is_deleted = 0").Find(&hosts).Error; err != nil {
			return err
		}
		for _, host := range hosts {
			used := strOr(host.UpstreamServiceID, "") == id
			for _, raw := range host.Locations {
				if loc, ok := raw.(map[string]any); ok {
					used = used || loc[colUpstreamServiceID] == id
				}
			}
			if used {
				err := errs.Validation("This upstream service is used by a proxy host")
				err.Status = 409
				return err
			}
		}
		if err := tx.Model(&model.ProxyHost{}).Where("upstream_service_id = ? AND is_deleted = 1", id).Update(colUpstreamServiceID, nil).Error; err != nil {
			return err
		}
		return tx.Delete(&service).Error
	})
}

type upstreamFile struct {
	path     string
	previous *string
	content  *string
}

func upstreamFiles(id string, config *nginx.UpstreamConfig) ([]upstreamFile, error) {
	name, err := nginx.UpstreamName(id)
	if err != nil {
		return nil, err
	}
	base := filepath.Join(nginx.DataDir(), "nginx", "upstream_service", name)
	files := []upstreamFile{{path: base + ".conf"}, {path: base + ".location"}}
	if config != nil {
		files[0].content = &config.Conf
		files[1].content = &config.Location
	}
	var changes []upstreamFile
	for _, file := range files {
		previous, err := os.ReadFile(file.path)
		if err == nil {
			file.previous = new(string(previous))
		} else if !os.IsNotExist(err) {
			return nil, errs.Internal("read upstream configuration", err)
		}
		if (file.previous == nil) != (file.content == nil) || strOr(file.previous, "") != strOr(file.content, "") {
			changes = append(changes, file)
		}
	}
	return changes, nil
}

func writeUpstreamFile(path string, content *string) error {
	if content == nil {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".upstream-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.WriteString(*content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func restoreUpstreamFiles(applied []upstreamFile, reload func() error) error {
	var result error
	for _, file := range slices.Backward(applied) {
		result = errors.Join(result, writeUpstreamFile(file.path, file.previous))
	}
	if len(applied) > 0 {
		result = errors.Join(result, reload())
	}
	return result
}

// Keep the database and nginx files consistent when a write, nginx test,
// reload or database commit fails. The mutex is held by the caller.
func applyUpstreamConfig(id string, config *nginx.UpstreamConfig, persist func(*gorm.DB) error) error {
	return applyUpstreamConfigWithNginx(id, config, persist, nginx.Test, nginx.Reload)
}

func applyUpstreamConfigWithNginx(id string, config *nginx.UpstreamConfig, persist func(*gorm.DB) error, test, reload func() error) error {
	changes, err := upstreamFiles(id, config)
	if err != nil {
		return err
	}
	var applied []upstreamFile
	err = database.DB().Transaction(func(tx *gorm.DB) error {
		if err := persist(tx); err != nil {
			return err
		}
		if len(changes) == 0 {
			return nil
		}
		if err := test(); err != nil {
			return errs.Configuration("Nginx rejected the upstream configuration. Check the nginx error log.")
		}
		for _, change := range changes {
			if err := writeUpstreamFile(change.path, change.content); err != nil {
				return errs.Internal("write upstream configuration", err)
			}
			applied = append(applied, change)
		}
		return reload()
	})
	if err != nil {
		if restoreErr := restoreUpstreamFiles(applied, reload); restoreErr != nil {
			return errs.Internal("restore upstream configuration", errors.Join(err, restoreErr))
		}
		return errs.Wrap(err, "save upstream configuration")
	}
	return nil
}

// Recreate missing upstream includes before regenerating proxy hosts. This
// also repairs data restored from a database-only backup.
func regenerateUpstreams(dryRun bool, logf func(string, ...any)) error {
	rows, err := ListUpstreamServices(access.Internal())
	if err != nil {
		return err
	}
	logf("[Upstream Service] Found %d rows to process...", len(rows))
	var changes []upstreamFile
	for _, service := range rows {
		config, err := nginx.RenderUpstream(service)
		if err != nil {
			return err
		}
		if dryRun {
			continue
		}
		files, err := upstreamFiles(service.ID, &config)
		if err != nil {
			return err
		}
		changes = append(changes, files...)
	}
	var applied []upstreamFile
	for _, change := range changes {
		if err = writeUpstreamFile(change.path, change.content); err != nil {
			break
		}
		applied = append(applied, change)
	}
	if err == nil && len(applied) > 0 {
		err = nginx.Reload()
	}
	if err != nil {
		return errs.Internal("regenerate upstream configuration", errors.Join(err, restoreUpstreamFiles(applied, nginx.Reload)))
	}
	return nil
}
