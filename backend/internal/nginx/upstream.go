package nginx

import (
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"npm/internal/errs"
	"npm/internal/model"
)

var (
	patternUpstreamID = regexp.MustCompile(`^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$`)
	patternDNSLabel   = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
	upstreamRetry     = []string{"error", "timeout", "http_502", "http_503", "http_504"}
)

// UpstreamConfig contains a shared upstream block and the corresponding
// include file for proxy locations. Neither includes user-supplied directives.
type UpstreamConfig struct {
	Conf     string
	Location string
}

// UpstreamName returns the stable nginx identifier used by the v2 fork.
func UpstreamName(id string) (string, error) {
	if !patternUpstreamID.MatchString(id) {
		return "", errs.Validation("Invalid upstream service ID")
	}
	return "npm_upstream_" + strings.ReplaceAll(id, "-", "_"), nil
}

// IsDefaultProxyLocation recognises a prefix location that replaces location /.
func IsDefaultProxyLocation(path string) bool {
	path = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(path), "^~"))
	return path == "/" || path == `"/"`
}

// Only derive the include filename from the validated ID, never use an
// upstream_name supplied by an API caller or stored in a location's JSON.
func bindUpstream(bindings map[string]any) error {
	delete(bindings, "upstream_name")
	if bindings["upstream_service_id"] == nil {
		return nil
	}
	id, ok := bindings["upstream_service_id"].(string)
	if !ok {
		return UnsafeValue("Invalid upstream service ID")
	}
	name, err := UpstreamName(id)
	if err != nil {
		return UnsafeValue("Invalid upstream service ID")
	}
	bindings["upstream_name"] = name
	return nil
}

func validUpstreamAddress(address string) bool {
	if addr, err := netip.ParseAddr(address); err == nil {
		return addr.Zone() == ""
	}
	if address == "" || len(address) > 253 {
		return false
	}
	for _, label := range strings.Split(strings.TrimSuffix(address, "."), ".") {
		if !patternDNSLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func validRetryOptions(options []string) bool {
	seen := make(map[string]bool, len(options))
	for _, option := range options {
		if seen[option] || !slices.Contains(upstreamRetry, option) {
			return false
		}
		seen[option] = true
	}
	return true
}

func upstreamServerLines(servers []model.UpstreamServer) ([]string, error) {
	if len(servers) == 0 || len(servers) > 50 {
		return nil, errs.Validation("Invalid upstream settings or missing primary server")
	}
	lines := make([]string, 0, len(servers))
	endpoints := make(map[string]bool, len(servers))
	hasPrimary := false
	for _, server := range servers {
		if !validUpstreamAddress(server.Address) || server.Port < 1 || server.Port > 65535 ||
			server.MaxFails < 0 || server.MaxFails > 100 || server.FailTimeout < 1 || server.FailTimeout > 3600 {
			return nil, errs.Validation("Invalid upstream server")
		}
		endpoint := net.JoinHostPort(server.Address, strconv.Itoa(server.Port))
		key := strings.ToLower(endpoint)
		if endpoints[key] {
			return nil, errs.Validation("Duplicate upstream server")
		}
		endpoints[key] = true
		backup := ""
		if server.Backup {
			backup = " backup"
		} else {
			hasPrimary = true
		}
		lines = append(lines, fmt.Sprintf("    server %s max_fails=%d fail_timeout=%ds%s;",
			endpoint, server.MaxFails, server.FailTimeout, backup))
	}
	if !hasPrimary {
		return nil, errs.Validation("Invalid upstream settings or missing primary server")
	}
	return lines, nil
}

// RenderUpstream validates all nginx-bound parameters before producing either
// config file. The location include is usable from any proxy host or custom
// location and preserves the existing v2 file format.
func RenderUpstream(service model.UpstreamService) (UpstreamConfig, error) {
	name, err := UpstreamName(service.ID)
	if err != nil {
		return UpstreamConfig{}, err
	}
	if strings.TrimSpace(service.Name) == "" || utf8.RuneCountInString(service.Name) > 100 ||
		(service.Scheme != "http" && service.Scheme != "https") ||
		service.ZoneKB < 64 || service.ZoneKB > 4096 || service.ConnectTimeout < 1 || service.ConnectTimeout > 75 ||
		!validRetryOptions(service.RetryOn) {
		return UpstreamConfig{}, errs.Validation("Invalid upstream settings")
	}
	servers, err := upstreamServerLines(service.Servers)
	if err != nil {
		return UpstreamConfig{}, err
	}
	conf := fmt.Sprintf("upstream %s {\n    zone %s %dk;\n%s\n}\n", name, name, service.ZoneKB, strings.Join(servers, "\n"))
	retry := strings.Join(service.RetryOn, " ")
	if retry == "" {
		retry = "off"
	}
	location := fmt.Sprintf("include conf.d/include/proxy-headers.conf;\n"+
		"proxy_http_version 1.1;\nset $forward_scheme %s;\nproxy_connect_timeout %ds;\n"+
		"proxy_next_upstream %s;\nproxy_pass %s://%s;\n",
		service.Scheme, service.ConnectTimeout, retry, service.Scheme, name)
	return UpstreamConfig{Conf: conf, Location: location}, nil
}
