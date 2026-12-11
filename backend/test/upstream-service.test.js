import assert from "node:assert/strict";
import test from "node:test";
import { getUpstreamName, renderUpstreamLocation, renderUpstreamService } from "../lib/upstream-service.js";

const service = {
	id: "ab5de87a-34b1-42b8-8bc0-964419a5a740",
	name: "ntfy",
	scheme: "http",
	zone_kb: 64,
	connect_timeout: 3,
	retry_on: ["error", "timeout", "http_502", "http_503", "http_504"],
	servers: [
		{ address: "192.0.2.10", port: 6003, max_fails: 1, fail_timeout: 10, backup: false },
		{ address: "2001:db8::11", port: 6003, max_fails: 1, fail_timeout: 10, backup: true },
	],
};

test("renders a stable upstream with a shared zone and an IPv6 backup", () => {
	const name = getUpstreamName(service.id);
	assert.equal(renderUpstreamService(service), [
		`upstream ${name} {`,
		`    zone ${name} 64k;`,
		"    server 192.0.2.10:6003 max_fails=1 fail_timeout=10s;",
		"    server [2001:db8::11]:6003 max_fails=1 fail_timeout=10s backup;",
		"}",
		"",
	].join("\n"));
	assert.equal(renderUpstreamService({ ...service, name: "Notifications" }), renderUpstreamService(service));
	const location = renderUpstreamLocation(service);
	assert.match(location, /proxy_connect_timeout 3s;/);
	assert.match(location, /proxy_next_upstream error timeout http_502 http_503 http_504;/);
	assert.ok(location.includes(`proxy_pass http://${name};`));
});

test("rejects malformed or duplicate upstream values and services with only backup servers", () => {
	const primary = service.servers[0];
	assert.throws(() => renderUpstreamService({ ...service, id: "invalid" }), /Invalid upstream service ID/);
	assert.throws(() => renderUpstreamService({ ...service, servers: [service.servers[1]] }), /missing primary server/);
	assert.throws(() => renderUpstreamService({ ...service, servers: [primary, primary] }), /Duplicate upstream server/);
	assert.throws(() => renderUpstreamService({ ...service, servers: [{ ...primary, address: "a; invalid" }] }), /Invalid upstream server/);
	assert.throws(() => renderUpstreamService({ ...service, retry_on: ["non_idempotent"] }), /Invalid upstream settings/);
});
