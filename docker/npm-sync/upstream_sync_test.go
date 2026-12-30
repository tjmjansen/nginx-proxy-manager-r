package sync

import (
	"testing"

	"github.com/toyonix/nginx-proxy-manager-sync/internal/npm"
)

func TestCertificateSyncMinimumVersion(t *testing.T) {
	if got := npm.MinCertificateVersion; got != (npm.Version{Major: 1}) {
		t.Fatalf("certificate sync minimum version = %v, want 1.0.0", got)
	}
	e := newEnv(t)
	e.master.Version = [3]int{1, 0, 0}
	e.backup.Version = [3]int{1, 0, 0}
	cert := e.master.AddLetsEncrypt([]string{"example.com"}, days(60))
	e.master.AddHost(proxyPath, map[string]any{"domain_names": []string{"a.example.com"}, "certificate_id": cert})
	if result := e.run(); !result.Succeeded() || len(e.backup.CertList()) != 1 {
		t.Fatalf("certificate sync at 1.0.0 failed: %+v", result.Backups[0])
	}
}

func TestCompareUpstreamsUsesStableIDs(t *testing.T) {
	service := npm.UpstreamService{
		ID: "ab5de87a-34b1-42b8-8bc0-964419a5a740",
		UpstreamSettings: npm.UpstreamSettings{Name: "ntfy", Scheme: "http"},
	}
	replica := service
	replica.Name = "Old name"
	plan := compareUpstreams([]npm.UpstreamService{service}, []npm.UpstreamService{replica})
	if !plan.desired[service.ID] || len(plan.remove) != 0 || len(plan.save) != 1 || plan.save[0].action != ActionUpdated {
		t.Fatalf("unexpected plan for renamed service: %#v", plan)
	}

	plan = compareUpstreams([]npm.UpstreamService{service}, []npm.UpstreamService{service})
	if len(plan.save) != 1 || plan.save[0].action != ActionUnchanged {
		t.Fatalf("unchanged service would be written again: %#v", plan)
	}
}

func TestV3SyncRefusesV2Peer(t *testing.T) {
	t.Setenv("NPM_SYNC_REQUIRE_V3", "true")
	for _, primaryVersion := range []int{2, 3} {
		e := newEnv(t)
		e.master.Version = [3]int{primaryVersion, 0, 0}
		e.backup.Version = [3]int{5 - primaryVersion, 0, 0}
		e.master.AddHost(proxyPath, map[string]any{"domain_names": []string{"example.test"}})
		if res := e.run(); res.Succeeded() {
			t.Fatalf("sync unexpectedly accepted primary %d and replica %d", primaryVersion, 5-primaryVersion)
		}
	}
}

func TestDesiredPayloadRequiresUpstreamOnReplica(t *testing.T) {
	id := "ab5de87a-34b1-42b8-8bc0-964419a5a740"
	host := npm.Host{Fields: map[string]any{"upstream_service_id": id}}
	if _, _, skipped := desiredPayload(&ProxyHostSpec, host, HostEnv{}); skipped == "" {
		t.Fatal("proxy host is writable without its upstream")
	}
	payload, _, skipped := desiredPayload(&ProxyHostSpec, host, HostEnv{Upstreams: map[string]bool{id: true}})
	if skipped != "" || payload["upstream_service_id"] != id {
		t.Fatalf("upstream reference was not preserved: %v, %s", payload, skipped)
	}
}

func TestDesiredPayloadPreservesLocationUpstreamAndAccessList(t *testing.T) {
	const id = "ab5de87a-34b1-42b8-8bc0-964419a5a740"
	host := npm.Host{Fields: map[string]any{
		"locations": []any{map[string]any{"path": "/api/", "upstream_service_id": id, "access_list_id": 1}},
	}}
	env := HostEnv{AccessListMap: map[int]int{1: 2}}
	if _, _, skipped := desiredPayload(&ProxyHostSpec, host, env); skipped == "" {
		t.Fatal("proxy host is writable without its location upstream")
	}
	env.Upstreams = map[string]bool{id: true}
	payload, _, skipped := desiredPayload(&ProxyHostSpec, host, env)
	if skipped != "" {
		t.Fatal(skipped)
	}
	location := payload["locations"].([]any)[0].(map[string]any)
	if location["upstream_service_id"] != id || npm.IntField(location, "access_list_id") != 2 {
		t.Fatalf("unexpected location: %#v", location)
	}
}
