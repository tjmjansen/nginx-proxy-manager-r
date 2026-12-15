import express from "express";
import errs from "../lib/error.js";
import jwtdecode from "../lib/express/jwt-decode.js";
import { getNpmSyncConfig, httpUrl } from "../lib/npm-sync.js";

const router = express.Router({ caseSensitive: true, strict: true });

router.use(jwtdecode());
router.use((_, res, next) => {
	if (!res.locals.access.isAdmin()) {
		throw new errs.PermissionError();
	}
	next();
});

function workerRequest(workerUrl, path, method = "GET") {
	const username = process.env.NPM_SYNC_WEB_USERNAME || "admin";
	const password = process.env.NPM_SYNC_WEB_PASSWORD;
	const headers = password
		? { Authorization: `Basic ${Buffer.from(`${username}:${password}`).toString("base64")}` }
		: {};
	return fetch(new URL(path, workerUrl), { method, headers, redirect: "error", signal: AbortSignal.timeout(7000) });
}

router.get("/", async (_, res) => {
	const { enabled, workerUrl, dashboard } = getNpmSyncConfig();
	if (!enabled) {
		return res.send({ status: "disabled", dashboard: null });
	}
	if (!workerUrl) {
		return res.send({ status: "unavailable", dashboard });
	}

	try {
		const response = await workerRequest(workerUrl, "/api/v1/status");
		if (!response.ok) {
			await response.body?.cancel();
			return res.send({ status: "unavailable", dashboard });
		}
		const worker = await response.json();
		const results = (worker.lastRun?.backups ?? []).flatMap((backup) => {
			const url = httpUrl(backup?.url);
			if (!url) {
				return [];
			}
			return [{
				url: url.origin,
				objects: (backup.objects ?? []).map((item) => ({
					name: String(item.name),
					type: String(item.type),
					action: String(item.action),
					message: item.message ?? "",
					dry_run: item.dryRun === true,
					failed: item.failed === true,
					expires_on: item.expiresOn ?? null,
					last_copied: item.lastCopied ?? null,
				})),
			}];
		});
		const errors = results.flatMap(({ objects }) =>
			objects.filter(({ action, failed }) => action === "error" || failed).map(({ name, type }) => ({ name, type })),
		);
		return res.send({
			status: "reachable",
			dashboard,
			running: worker.running === true,
			dry_run: worker.dryRun === true,
			cron: typeof worker.cron === "string" ? worker.cron : null,
			next_run: worker.nextRun ?? null,
			last_run: worker.lastRun?.started ?? null,
			last_run_ok: worker.lastRun ? worker.ready === true : null,
			instances: (worker.instances ?? []).flatMap((instance) => {
				const url = httpUrl(instance?.url);
				if (!url || !["master", "backup"].includes(instance.role)) {
					return [];
				}
				return [{ role: instance.role, url: url.origin, reachable: instance.reachable === true }];
			}),
			errors,
			results,
		});
	} catch {
		return res.send({ status: "unavailable", dashboard });
	}
});

router.get("/logs", async (req, res) => {
	const { enabled, workerUrl } = getNpmSyncConfig();
	if (!enabled || !workerUrl) {
		return res.status(503).send({ error: { message: "npm-sync.unavailable" } });
	}
	const level = req.query.level ?? "info";
	if (!["debug", "info", "warn", "error"].includes(level)) {
		throw new errs.ValidationError("Invalid NPM Sync log level");
	}
	try {
		const response = await workerRequest(workerUrl, `/api/v1/logs?level=${level}`);
		if (response.ok) {
			const { entries } = await response.json();
			return res.send({
				entries: (entries ?? []).map(({ time, level, line }) => ({ time, level, line })),
			});
		}
		await response.body?.cancel();
	} catch {
		// Treat timeouts and connection failures as an unavailable worker.
	}
	return res.status(503).send({ error: { message: "npm-sync.unavailable" } });
});

router.post("/logs/clear", async (_, res) => {
	const { enabled, workerUrl } = getNpmSyncConfig();
	if (enabled && workerUrl) {
		try {
			const response = await workerRequest(workerUrl, "/api/v1/logs/clear", "POST");
			await response.body?.cancel();
			if (response.ok) {
				return res.send({ cleared: true });
			}
		} catch {
			// Treat timeouts and connection failures as an unavailable worker.
		}
	}
	return res.status(503).send({ error: { message: "npm-sync.unavailable" } });
});

router.post("/run", async (_, res) => {
	const { enabled, workerUrl } = getNpmSyncConfig();
	if (!enabled) {
		return res.status(503).send({ error: { message: "npm-sync.disabled" } });
	}
	if (!workerUrl) {
		return res.status(503).send({ error: { message: "npm-sync.unavailable" } });
	}
	try {
		const response = await workerRequest(workerUrl, "/api/v1/sync", "POST");
		await response.body?.cancel();
		if (response.ok) {
			return res.status(202).send({ accepted: true });
		}
		if (response.status === 409) {
			return res.status(409).send({ error: { message: "npm-sync.running" } });
		}
	} catch {
		// Treat timeouts and connection failures as an unavailable worker.
	}
	return res.status(503).send({ error: { message: "npm-sync.unavailable" } });
});

export default router;
