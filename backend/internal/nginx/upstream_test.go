package nginx

import (
	"strings"
	"testing"

	"npm/internal/model"
	"npm/internal/types"
)

func upstreamFixture() model.UpstreamService {
	return model.UpstreamService{
		ID: "ab5de87a-34b1-42b8-8bc0-964419a5a740", Name: "Test service", Scheme: "http", ZoneKB: 64, ConnectTimeout: 3,
		RetryOn: types.JSONStrings{"error", "timeout", "http_502", "http_503", "http_504"},
		Servers: []model.UpstreamServer{
			{Address: "192.0.2.10", Port: 6003, MaxFails: 1, FailTimeout: 10},
			{Address: "2001:db8::11", Port: 6003, MaxFails: 1, FailTimeout: 10, Backup: true},
		},
	}
}

func TestRenderUpstreamMatchesLegacyConfig(t *testing.T) {
	service := upstreamFixture()
	got, err := RenderUpstream(service)
	if err != nil {
		t.Fatal(err)
	}
	want := "upstream npm_upstream_ab5de87a_34b1_42b8_8bc0_964419a5a740 {\n" +
		"    zone npm_upstream_ab5de87a_34b1_42b8_8bc0_964419a5a740 64k;\n" +
		"    server 192.0.2.10:6003 max_fails=1 fail_timeout=10s;\n" +
		"    server [2001:db8::11]:6003 max_fails=1 fail_timeout=10s backup;\n}\n"
	if got.Conf != want {
		t.Fatalf("config = %q, want %q", got.Conf, want)
	}
	wantLocation := "include conf.d/include/proxy-headers.conf;\nproxy_http_version 1.1;\n" +
		"set $forward_scheme http;\nproxy_connect_timeout 3s;\nproxy_next_upstream error timeout http_502 http_503 http_504;\n" +
		"proxy_pass http://npm_upstream_ab5de87a_34b1_42b8_8bc0_964419a5a740;\n"
	if got.Location != wantLocation {
		t.Fatalf("location = %q, want %q", got.Location, wantLocation)
	}
	service.Name = "Renamed service"
	if renamed, err := RenderUpstream(service); err != nil || renamed != got {
		t.Fatalf("renaming changed config: %v, %v", renamed, err)
	}
	service.Scheme = "https"
	service.RetryOn = nil
	service.Servers[0].Address = "server.example.test."
	if https, err := RenderUpstream(service); err != nil || !strings.Contains(https.Location, "proxy_next_upstream off;") ||
		!strings.Contains(https.Location, "proxy_pass https://") || !strings.Contains(https.Conf, "server.example.test.:6003") {
		t.Fatalf("HTTPS config = %v, %v", https, err)
	}
}

func TestRenderUpstreamRejectsUnsafeConfig(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*model.UpstreamService)
	}{
		{"invalid ID", func(s *model.UpstreamService) { s.ID = "../../nginx.conf" }},
		{"blank name", func(s *model.UpstreamService) { s.Name = "  " }},
		{"long name", func(s *model.UpstreamService) { s.Name = strings.Repeat("a", 101) }},
		{"scheme injection", func(s *model.UpstreamService) { s.Scheme = "http; include evil" }},
		{"zone too small", func(s *model.UpstreamService) { s.ZoneKB = 63 }},
		{"zone too big", func(s *model.UpstreamService) { s.ZoneKB = 4097 }},
		{"invalid timeout", func(s *model.UpstreamService) { s.ConnectTimeout = 0 }},
		{"unsupported retry", func(s *model.UpstreamService) { s.RetryOn = []string{"non_idempotent"} }},
		{"duplicate retry", func(s *model.UpstreamService) { s.RetryOn = []string{"error", "error"} }},
		{"directive injection", func(s *model.UpstreamService) { s.Servers[0].Address = "a; include evil" }},
		{"variable", func(s *model.UpstreamService) { s.Servers[0].Address = "$host" }},
		{"IPv6 scope", func(s *model.UpstreamService) { s.Servers[0].Address = "fe80::1%eth0" }},
		{"host path", func(s *model.UpstreamService) { s.Servers[0].Address = "example.test/path" }},
		{"long address", func(s *model.UpstreamService) { s.Servers[0].Address = strings.Repeat("a", 254) }},
		{"empty address", func(s *model.UpstreamService) { s.Servers[0].Address = "" }},
		{"invalid port", func(s *model.UpstreamService) { s.Servers[0].Port = 65536 }},
		{"invalid max fails", func(s *model.UpstreamService) { s.Servers[0].MaxFails = -1 }},
		{"invalid fail timeout", func(s *model.UpstreamService) { s.Servers[0].FailTimeout = 3601 }},
		{"duplicate", func(s *model.UpstreamService) { s.Servers = append(s.Servers, s.Servers[0]) }},
		{"no servers", func(s *model.UpstreamService) { s.Servers = nil }},
		{"too many servers", func(s *model.UpstreamService) { s.Servers = make([]model.UpstreamServer, 51) }},
		{"backup only", func(s *model.UpstreamService) { s.Servers[0].Backup = true }},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := upstreamFixture()
			test.change(&service)
			if config, err := RenderUpstream(service); err == nil || config != (UpstreamConfig{}) {
				t.Fatalf("unsafe config = %+v, error = %v", config, err)
			}
		})
	}
}

func TestRenderUpstreamProxyHostLocations(t *testing.T) {
	service := upstreamFixture()
	name, err := UpstreamName(service.ID)
	if err != nil {
		t.Fatal(err)
	}
	host := map[string]any{
		"id": 1, "enabled": true, "domain_names": []string{"upstream.example.test"},
		"forward_scheme": "http", "forward_host": "127.0.0.1", "forward_port": 80,
		"allow_websocket_upgrade": true, "upstream_service_id": service.ID,
		"upstream_name": "../../evil",
		"locations": []map[string]any{
			{"path": "/api", "upstream_service_id": service.ID, "upstream_name": "../../evil"},
			{"path": "/single", "forward_host": "127.0.0.1", "forward_scheme": "http", "forward_port": 8080, "upstream_name": name},
		},
	}
	out, err := Render("proxy_host", host)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, name+".location;") != 2 || strings.Contains(out, "../../evil") || !strings.Contains(out, "proxy_pass       http://127.0.0.1:8080") {
		t.Fatalf("incorrect upstream/direct location rendering:\n%s", out)
	}
	host["locations"] = []map[string]any{{"path": `^~ "/"`, "upstream_service_id": service.ID}}
	out, err = Render("proxy_host", host)
	if err != nil || strings.Count(out, name+".location;") != 1 || strings.Contains(out, "location / {") {
		t.Fatalf("custom default location: %s %v", out, err)
	}
	host["locations"] = []map[string]any{{"path": "/api", "upstream_service_id": "../../evil"}}
	if _, err := Render("proxy_host", host); err == nil {
		t.Fatal("an unsafe upstream ID must be rejected")
	}
}
