import { isIP } from "node:net";

export const upstreamIdPattern = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/;
const dnsLabelPattern = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/i;
const retryOptions = ["error", "timeout", "http_502", "http_503", "http_504"];

export const isDefaultProxyLocation = (path) => /^(?:\^~\s*)?(?:\/|"\/")$/.test(path);

const isIntegerBetween = (value, min, max) => Number.isInteger(value) && value >= min && value <= max;

const isServerAddress = (address) =>
	typeof address === "string" &&
	address === address.trim() &&
	!address.includes("%") &&
	(isIP(address) !== 0 ||
		(address.length <= 253 && address.replace(/\.$/, "").split(".").every((label) => dnsLabelPattern.test(label))));

export const getUpstreamName = (id) => {
	if (typeof id !== "string" || id.length !== 36 || !upstreamIdPattern.test(id)) {
		throw new Error("Invalid upstream service ID");
	}
	return `npm_upstream_${id.replaceAll("-", "_")}`;
};

export function renderUpstreamService(service) {
	if (!service) {
		throw new Error("Missing upstream service");
	}
	const name = getUpstreamName(service.id);
	if (
		!["http", "https"].includes(service.scheme) ||
		!isIntegerBetween(service.zone_kb, 64, 4096) ||
		!isIntegerBetween(service.connect_timeout, 1, 75) ||
		!Array.isArray(service.retry_on) ||
		!service.retry_on.every((option) => retryOptions.includes(option)) ||
		!Array.isArray(service.servers) ||
		service.servers.length > 50 ||
		!service.servers.some((server) => server?.backup === false)
	) {
		throw new Error("Invalid upstream settings or missing primary server");
	}

	const endpoints = new Set();
	const servers = service.servers.map((server) => {
		if (
			!server ||
			!isServerAddress(server.address) ||
			!isIntegerBetween(server.port, 1, 65535) ||
			!isIntegerBetween(server.max_fails, 0, 100) ||
			!isIntegerBetween(server.fail_timeout, 1, 3600) ||
			typeof server.backup !== "boolean"
		) {
			throw new Error("Invalid upstream server");
		}

		const address = isIP(server.address) === 6 ? `[${server.address}]` : server.address;
		const endpoint = `${address}:${server.port}`;
		const endpointKey = endpoint.toLowerCase();
		if (endpoints.has(endpointKey)) {
			throw new Error("Duplicate upstream server");
		}
		endpoints.add(endpointKey);
		const backup = server.backup ? " backup" : "";
		return `    server ${endpoint} max_fails=${server.max_fails} fail_timeout=${server.fail_timeout}s${backup};`;
	});

	return [`upstream ${name} {`, `    zone ${name} ${service.zone_kb}k;`, ...servers, "}", ""].join("\n");
}

export function renderUpstreamLocation(service) {
	const name = getUpstreamName(service.id);
	return [
		"include conf.d/include/proxy-headers.conf;",
		"proxy_http_version 1.1;",
		`set $forward_scheme ${service.scheme};`,
		`proxy_connect_timeout ${service.connect_timeout}s;`,
		`proxy_next_upstream ${service.retry_on.join(" ") || "off"};`,
		`proxy_pass ${service.scheme}://${name};`,
		"",
	].join("\n");
}
