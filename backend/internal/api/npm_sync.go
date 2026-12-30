package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"npm/internal/access"
	"npm/internal/api/httpx"
	"npm/internal/errs"

	"github.com/go-chi/chi/v5"
)

const (
	syncUnavailable = "npm-sync.unavailable"
	syncStatusField = "status"
	syncErrorLevel  = "error"
)

var syncWorkerClient = &http.Client{
	Timeout: 7 * time.Second,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func registerNpmSync(r chi.Router) {
	r.Get("/npm-sync", syncAdmin(syncStatus))
	r.Get("/npm-sync/logs", syncAdmin(syncLogs))
	r.Post("/npm-sync/logs/clear", syncAdmin(syncControl("/api/v1/logs/clear", http.StatusOK, "cleared")))
	r.Post("/npm-sync/run", syncAdmin(syncControl("/api/v1/sync", http.StatusAccepted, "accepted")))
}

func syncAdmin(h http.HandlerFunc) http.HandlerFunc {
	return authed(func(w http.ResponseWriter, r *http.Request, a *access.Access) {
		if !a.IsAdmin() {
			httpx.Error(w, r, errs.Permission(nil))
			return
		}
		h(w, r)
	})
}

func syncEnabled() bool {
	return slices.Contains([]string{"1", "true", "yes", "on"}, strings.ToLower(strings.TrimSpace(os.Getenv("NPM_SYNC_ENABLED"))))
}

func syncURL(value string) *url.URL {
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil
	}
	return u
}

// Only fixed worker API paths are used. The base URL is supplied by the operator.
func syncWorkerRequest(r *http.Request, method, path string, response any) (int, error) {
	workerURL := os.Getenv("NPM_SYNC_URL")
	if workerURL == "" {
		workerURL = "http://127.0.0.1:8080"
	}
	base := syncURL(workerURL)
	if base == nil {
		return 0, errors.New("invalid NPM Sync worker URL")
	}
	req, err := http.NewRequestWithContext(r.Context(), method, base.Scheme+"://"+base.Host+path, nil) // #nosec G704 -- Worker origin is operator configuration and only fixed API paths are forwarded.
	if err != nil {
		return 0, err
	}
	if password := os.Getenv("NPM_SYNC_WEB_PASSWORD"); password != "" {
		username := os.Getenv("NPM_SYNC_WEB_USERNAME")
		if username == "" {
			username = "admin"
		}
		req.SetBasicAuth(username, password)
	}
	res, err := syncWorkerClient.Do(req) // #nosec G704 -- Only the operator-configured worker is contacted, with redirects disabled.
	if err != nil {
		return 0, err
	}
	defer func() { _ = res.Body.Close() }()
	if response != nil && res.StatusCode == http.StatusOK {
		err = json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(response)
	}
	return res.StatusCode, err
}

type syncObject struct {
	Name       string  `json:"name"`
	Type       string  `json:"type"`
	Action     string  `json:"action"`
	Message    string  `json:"message"`
	DryRun     bool    `json:"dry_run"`
	Failed     bool    `json:"failed"`
	ExpiresOn  *string `json:"expires_on"`
	LastCopied *string `json:"last_copied"`
}

type syncWorkerObject struct {
	syncObject
	DryRun     bool    `json:"dryRun"`
	ExpiresOn  *string `json:"expiresOn"`
	LastCopied *string `json:"lastCopied"`
}

type syncInstance struct {
	Role      string `json:"role"`
	URL       string `json:"url"`
	Reachable bool   `json:"reachable"`
}

type syncWorkerStatus struct {
	Running   bool
	DryRun    bool
	Ready     bool
	Cron      *string
	NextRun   *string
	Instances []syncInstance
	LastRun   *syncWorkerRun
}

type syncWorkerRun struct {
	Started *string
	Backups []syncWorkerBackup
}

type syncWorkerBackup struct {
	URL     string
	Objects []syncWorkerObject
}

type syncLogEntry struct {
	Time  string `json:"time"`
	Level string `json:"level"`
	Line  string `json:"line"`
}

func syncStatus(w http.ResponseWriter, r *http.Request) {
	if !syncEnabled() {
		httpx.OK(w, map[string]any{syncStatusField: "disabled", "dashboard": nil})
		return
	}
	out := map[string]any{syncStatusField: "unavailable", "dashboard": nil}
	if dashboard := syncURL(os.Getenv("NPM_SYNC_DASHBOARD_URL")); dashboard != nil {
		out["dashboard"] = dashboard.String()
	}
	var status syncWorkerStatus
	code, err := syncWorkerRequest(r, http.MethodGet, "/api/v1/status", &status)
	if err == nil && code == http.StatusOK {
		addSyncStatus(out, status)
	}
	httpx.OK(w, out)
}

func addSyncStatus(out map[string]any, status syncWorkerStatus) {
	out[syncStatusField] = "reachable"
	out["running"], out["dry_run"], out["cron"] = status.Running, status.DryRun, status.Cron
	out["next_run"] = status.NextRun
	instances := []syncInstance{}
	for _, instance := range status.Instances {
		if u := syncURL(instance.URL); u != nil && (instance.Role == "master" || instance.Role == "backup") {
			instance.URL = u.Scheme + "://" + u.Host
			instances = append(instances, instance)
		}
	}
	out["instances"] = instances
	out["last_run"], out["last_run_ok"] = nil, nil
	results := []map[string]any{}
	failures := []map[string]string{}
	if status.LastRun != nil {
		out["last_run"], out["last_run_ok"] = status.LastRun.Started, status.Ready
		for _, backup := range status.LastRun.Backups {
			u := syncURL(backup.URL)
			if u == nil {
				continue
			}
			objects := make([]syncObject, 0, len(backup.Objects))
			for _, item := range backup.Objects {
				obj := item.syncObject
				obj.DryRun, obj.ExpiresOn, obj.LastCopied = item.DryRun, item.ExpiresOn, item.LastCopied
				objects = append(objects, obj)
				if obj.Failed || obj.Action == syncErrorLevel {
					failures = append(failures, map[string]string{"name": obj.Name, "type": obj.Type})
				}
			}
			results = append(results, map[string]any{"url": u.Scheme + "://" + u.Host, "objects": objects})
		}
	}
	out["results"], out["errors"] = results, failures
}

func syncLogs(w http.ResponseWriter, r *http.Request) {
	if !syncEnabled() {
		syncError(w, r, http.StatusServiceUnavailable, syncUnavailable)
		return
	}
	level := r.URL.Query().Get("level")
	if level == "" {
		level = "info"
	}
	if !slices.Contains([]string{"debug", "info", "warn", syncErrorLevel}, level) {
		httpx.Error(w, r, errs.Validation("Invalid NPM Sync log level"))
		return
	}
	var logs struct {
		Entries []syncLogEntry `json:"entries"`
	}
	code, err := syncWorkerRequest(r, http.MethodGet, "/api/v1/logs?level="+level, &logs)
	if err != nil || code != http.StatusOK {
		syncError(w, r, http.StatusServiceUnavailable, syncUnavailable)
		return
	}
	if logs.Entries == nil {
		logs.Entries = []syncLogEntry{}
	}
	httpx.OK(w, logs)
}

func syncControl(path string, success int, result string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !syncEnabled() {
			message := syncUnavailable
			if success == http.StatusAccepted {
				message = "npm-sync.disabled"
			}
			syncError(w, r, http.StatusServiceUnavailable, message)
			return
		}
		code, err := syncWorkerRequest(r, http.MethodPost, path, nil)
		switch {
		case err == nil && code >= 200 && code < 300:
			httpx.JSON(w, success, map[string]bool{result: true})
		case err == nil && code == http.StatusConflict && success == http.StatusAccepted:
			syncError(w, r, http.StatusConflict, "npm-sync.running")
		default:
			syncError(w, r, http.StatusServiceUnavailable, syncUnavailable)
		}
	}
}

func syncError(w http.ResponseWriter, r *http.Request, code int, message string) {
	err := errs.Validation(message)
	err.Status = code
	httpx.Error(w, r, err)
}
