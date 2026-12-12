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
