package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"npm/internal/model"
	"npm/internal/nginx"
)

func TestUpstreamAPI(t *testing.T) {
	openDB(t)
	nginx.SetDataDir(t.TempDir())
	t.Cleanup(func() { nginx.SetDataDir("") })
	const endpoint = "/nginx/upstream-services"
	if rec := call(t, http.MethodGet, endpoint, "", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("unauthenticated list: %d %s", rec.Code, rec.Body.String())
	}
	created := call(t, http.MethodPost, "/users", "", map[string]any{
		"name": "Admin", "nickname": "Admin", "email": "upstream-admin@example.test",
		"auth": map[string]any{"type": "password", "secret": "correct-horse"},
	})
	if created.Code != http.StatusCreated {
		t.Fatal(created.Body.String())
	}
	login := call(t, http.MethodPost, "/tokens", "", map[string]any{"identity": "upstream-admin@example.test", "secret": "correct-horse"})
	var tok struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &tok); err != nil || tok.Token == "" {
		t.Fatalf("login: %d %s %v", login.Code, login.Body.String(), err)
	}
	payload := map[string]any{
		"name": "API backend", "scheme": "http", "zone_kb": 64, "connect_timeout": 5,
		"retry_on": []string{}, "servers": []map[string]any{{"address": "127.0.0.1", "port": 8080, "max_fails": 0, "fail_timeout": 10, "backup": false}},
	}
	rec := call(t, http.MethodPost, endpoint, tok.Token, payload)
	var service model.UpstreamService
	if err := json.Unmarshal(rec.Body.Bytes(), &service); rec.Code != http.StatusCreated || err != nil || service.ID == "" {
		t.Fatalf("create: %d %s %v", rec.Code, rec.Body.String(), err)
	}
	const stableID = "12345678-1234-1234-1234-123456789abc"
	rec = call(t, http.MethodPut, endpoint+"/"+stableID, tok.Token, payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("upsert: %d %s", rec.Code, rec.Body.String())
	}
	rec = call(t, http.MethodGet, endpoint, tok.Token, nil)
	var services []model.UpstreamService
	if err := json.Unmarshal(rec.Body.Bytes(), &services); rec.Code != http.StatusOK || err != nil || len(services) != 2 {
		t.Fatalf("list: %d %s %v", rec.Code, rec.Body.String(), err)
	}
	delete(payload, "retry_on")
	if rec := call(t, http.MethodPost, endpoint, tok.Token, payload); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing retry_on: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(t, http.MethodDelete, endpoint+"/"+stableID, tok.Token, nil); rec.Code != http.StatusOK || rec.Body.String() != "true\n" {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
}
