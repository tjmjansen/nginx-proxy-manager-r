export function httpUrl(value) {
	const url = URL.parse(value ?? "");
	if (url && ["http:", "https:"].includes(url.protocol) && !url.username && !url.password) {
		return url;
	}
	return null;
}

export function getNpmSyncConfig(env = process.env) {
	const enabled = /^(1|true|yes|on)$/i.test((env.NPM_SYNC_ENABLED ?? "").trim());
	return {
		enabled,
		workerUrl: enabled ? httpUrl(env.NPM_SYNC_URL || "http://127.0.0.1:8080") : null,
		dashboard: enabled ? httpUrl(env.NPM_SYNC_DASHBOARD_URL)?.href ?? null : null,
	};
}
