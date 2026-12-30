package hostsvc

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"npm/internal/database"
	"npm/internal/errs"
	"npm/internal/model"
	"npm/internal/nginx"
	"npm/internal/types"

	"gorm.io/gorm"
)

func sampleUpstream() model.UpstreamService {
	return model.UpstreamService{
		Name: "Test backend", Scheme: "https", ZoneKB: 64, ConnectTimeout: 5,
		RetryOn: types.JSONStrings{"error", "timeout"},
		Servers: []model.UpstreamServer{{Address: "127.0.0.1", Port: 8080, MaxFails: 1, FailTimeout: 10}},
	}
}

func expectUpstreamStatus(t *testing.T, err error, status int) {
	t.Helper()
	var typed *errs.Error
	if !errors.As(err, &typed) || typed.Status != status {
		t.Fatalf("expected status %d, got %v", status, err)
	}
}

func TestUpstreamServiceLifecycle(t *testing.T) {
	service := sampleUpstream()
	_, err := SaveUpstreamService(manager(), service)
	expectUpstreamStatus(t, err, 403)
	_, err = ListUpstreamServices(manager())
	expectUpstreamStatus(t, err, 403)
	created, err := SaveUpstreamService(admin(), service)
	if err != nil {
		t.Fatal(err)
	}
	id := created.ID
	name, err := nginx.UpstreamName(id)
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(nginx.DataDir(), "nginx", "upstream_service", name)
	for _, ext := range []string{".conf", ".location"} {
		if _, err := os.Stat(base + ext); err != nil {
			t.Fatal(err)
		}
	}
	created.Name = "Renamed backend"
	created.ConnectTimeout = 12
	if _, err := SaveUpstreamService(admin(), *created); err != nil {
		t.Fatal(err)
	}
	rows, err := ListUpstreamServices(admin())
	if err != nil || len(rows) != 1 || rows[0].ID != id || rows[0].Name != created.Name || len(rows[0].Servers) != 1 {
		t.Fatalf("saved services: %+v %v", rows, err)
	}
	loc, err := os.ReadFile(base + ".location")
	if err != nil || !strings.Contains(string(loc), "proxy_connect_timeout 12s;") {
		t.Fatalf("updated location: %s %v", loc, err)
	}
	invalid := *created
	invalid.ConnectTimeout = 0
	_, err = SaveUpstreamService(admin(), invalid)
	expectUpstreamStatus(t, err, 400)
	locAfter, err := os.ReadFile(base + ".location")
	if err != nil || string(locAfter) != string(loc) {
		t.Fatal("invalid update changed the configuration")
	}
	// Simulate nginx rejecting a new config after the files were written.
	changed := *created
	changed.ConnectTimeout = 20
	config, err := nginx.RenderUpstream(changed)
	if err != nil {
		t.Fatal(err)
	}
	reloads := 0
	err = applyUpstreamConfigWithNginx(id, &config, func(tx *gorm.DB) error {
		return tx.Model(&model.UpstreamService{}).Where("id = ?", id).Update("connect_timeout", changed.ConnectTimeout).Error
	}, func() error { return nil }, func() error {
		reloads++
		if reloads == 1 {
			return errors.New("nginx reload failed")
		}
		return nil
	})
	if err == nil || reloads != 2 {
		t.Fatalf("expected rollback and reload: %v, reloads=%d", err, reloads)
	}
	var restored model.UpstreamService
	if err := database.DB().First(&restored, "id = ?", id).Error; err != nil || restored.ConnectTimeout != 12 {
		t.Fatalf("database rollback: %+v %v", restored, err)
	}
	locAfter, err = os.ReadFile(base + ".location")
	if err != nil || string(locAfter) != string(loc) {
		t.Fatal("nginx config was not restored")
	}
	if err := os.Remove(base + ".location"); err != nil {
		t.Fatal(err)
	}
	if err := regenerateUpstreams(false, func(string, ...any) {}); err != nil {
		t.Fatal(err)
	}
	if regenerated, err := os.ReadFile(base + ".location"); err != nil || string(regenerated) != string(loc) {
		t.Fatalf("regenerate location: %s %v", regenerated, err)
	}
	_, err = CreateProxyHost(manager(), ProxyInput{DomainNames: strs("denied-upstream.example.test"), UpstreamService: UpstreamRef{Set: true, ID: &id}})
	expectUpstreamStatus(t, err, 403)
	_, err = CreateProxyHost(admin(), ProxyInput{DomainNames: strs("unknown-upstream.example.test"), UpstreamService: UpstreamRef{Set: true, ID: new("00000000-0000-0000-0000-000000000001")}})
	expectUpstreamStatus(t, err, 400)
	proxy, err := CreateProxyHost(admin(), ProxyInput{
		DomainNames: strs("shared-upstream.example.test"), UpstreamService: UpstreamRef{Set: true, ID: &id},
		AllowWebsocketUpgrade: new(true), Locations: &[]LocationInput{{Path: "/api", UpstreamServiceID: &id}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if proxy.UpstreamServiceID == nil || *proxy.UpstreamServiceID != id {
		t.Fatal("upstream reference was not persisted")
	}
	conf, err := os.ReadFile(nginx.ConfigPath("proxy_host", proxy.ID))
	if err != nil || strings.Count(string(conf), name+".location;") != 2 || strings.Contains(string(conf), "proxy_pass       ://") {
		t.Fatalf("rendered config: %s %v", conf, err)
	}
	expectUpstreamStatus(t, DeleteUpstreamService(admin(), id), 409)
	_, err = UpdateProxyHost(admin(), proxy.ID, ProxyInput{UpstreamService: UpstreamRef{Set: true}})
	expectUpstreamStatus(t, err, 400)
	updated, err := UpdateProxyHost(admin(), proxy.ID, ProxyInput{
		UpstreamService: UpstreamRef{Set: true}, ForwardScheme: new("http"), ForwardHost: new("127.0.0.1"), ForwardPort: new(80),
	})
	if err != nil || updated.UpstreamServiceID != nil {
		t.Fatalf("switch to single backend: %+v %v", updated, err)
	}
	// The custom location still uses the upstream, including while disabled.
	if err := DisableProxyHost(admin(), proxy.ID); err != nil {
		t.Fatal(err)
	}
	expectUpstreamStatus(t, DeleteUpstreamService(admin(), id), 409)
	if err := DeleteProxyHost(admin(), proxy.ID); err != nil {
		t.Fatal(err)
	}
	if err := DeleteUpstreamService(admin(), id); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".conf", ".location"} {
		if _, err := os.Stat(base + ext); !os.IsNotExist(err) {
			t.Fatalf("upstream file still exists: %s", base+ext)
		}
	}
	expectUpstreamStatus(t, DeleteUpstreamService(admin(), id), 404)
}

func TestUpstreamReferenceJSON(t *testing.T) {
	for _, tc := range []struct {
		body string
		set  bool
		id   string
	}{
		{`{}`, false, ""},
		{`{"upstream_service_id":null}`, true, ""},
		{`{"upstream_service_id":"00000000-0000-0000-0000-000000000001"}`, true, "00000000-0000-0000-0000-000000000001"},
	} {
		var in ProxyInput
		if err := json.Unmarshal([]byte(tc.body), &in); err != nil || in.UpstreamService.Set != tc.set || strOr(in.UpstreamService.ID, "") != tc.id {
			t.Fatalf("decode %s: %+v %v", tc.body, in.UpstreamService, err)
		}
	}
}
