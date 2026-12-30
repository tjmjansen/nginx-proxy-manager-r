package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"npm/internal/token"
)

func TestNpmSyncAdminRoutes(t *testing.T) {
	openDB(t)
	user := call(t, http.MethodPost, "/users", "", map[string]any{
		"name": "Admin", "nickname": "Admin", "email": "sync@example.test",
		"auth": map[string]any{"type": "password", "secret": "test-password"},
	})
	if user.Code != http.StatusCreated {
		t.Fatal(user.Body.String())
	}
	admin, err := token.Sign(1, []string{"user", "admin"}, "1h")
	if err != nil {
		t.Fatal(err)
	}
	viewer := call(t, http.MethodPost, "/users", admin.Token, map[string]any{
		"name": "Viewer", "nickname": "Viewer", "email": "viewer@example.test",
	})
	if viewer.Code != http.StatusCreated {
		t.Fatal(viewer.Body.String())
	}
	nonAdmin, err := token.Sign(2, []string{"user"}, "1h")
	if err != nil {
		t.Fatal(err)
	}
	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, password, ok := r.BasicAuth()
		if !ok || username != "admin" || password != "test-worker-password" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.Method + " " + r.URL.RequestURI() {
		case "GET /api/v1/status":
			fmt.Fprint(w, `{"ready":true,"dryRun":true,"lastRun":{"backups":[{"url":"https://replica.test/path?ignore=1","objects":[{"name":"web","type":"upstream service","action":"error","dryRun":true}]}]}}`)
		case "GET /api/v1/logs?level=warn":
			fmt.Fprint(w, `{"entries":[{"time":"2026-01-01T00:00:00Z","level":"warn","line":"test log"}]}`)
		case "POST /api/v1/sync":
			w.WriteHeader(http.StatusAccepted)
		case "POST /api/v1/logs/clear":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer worker.Close()
	t.Setenv("NPM_SYNC_URL", worker.URL)
	t.Setenv("NPM_SYNC_WEB_USERNAME", "")
	t.Setenv("NPM_SYNC_WEB_PASSWORD", "test-worker-password")
	t.Setenv("NPM_SYNC_DASHBOARD_URL", "javascript:void(0)")
	t.Setenv("NPM_SYNC_ENABLED", "true")
	router := Router()
	assert := func(method, path, jwt string, code int, want ...string) {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		if jwt != "" {
			req.Header.Set("Authorization", "Bearer "+jwt)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		for _, part := range want {
			if !strings.Contains(rec.Body.String(), part) {
				t.Fatalf("%s %s: missing %s in %s", method, path, part, rec.Body.String())
			}
		}
	}
	assert(http.MethodGet, "/npm-sync", "", http.StatusForbidden)
	assert(http.MethodPost, "/npm-sync/run", nonAdmin.Token, http.StatusForbidden)
	assert(http.MethodGet, "/npm-sync", admin.Token, http.StatusOK, `"dashboard":null`, `"dry_run":true`, `"status":"reachable"`, `"url":"https://replica.test"`, `"name":"web"`)
	assert(http.MethodGet, "/npm-sync/logs?level=warn", admin.Token, http.StatusOK, "test log")
	assert(http.MethodGet, "/npm-sync/logs?level=other", admin.Token, http.StatusBadRequest)
	assert(http.MethodPost, "/npm-sync/run", admin.Token, http.StatusAccepted, `"accepted":true`)
	assert(http.MethodPost, "/npm-sync/logs/clear", admin.Token, http.StatusOK, `"cleared":true`)
	t.Setenv("NPM_SYNC_ENABLED", "")
	assert(http.MethodGet, "/npm-sync", admin.Token, http.StatusOK, `"status":"disabled"`)
	assert(http.MethodPost, "/npm-sync/run", admin.Token, http.StatusServiceUnavailable, "npm-sync.disabled")
}
