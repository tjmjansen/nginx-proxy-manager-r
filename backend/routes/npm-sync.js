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
		const errors = (worker.lastRun?.backups ?? []).flatMap((backup) =>
			(backup?.objects ?? [])
				.filter((item) => item?.action === "error" || item?.failed)
				.map(({ name, type }) => ({ name: String(name), type: String(type) })),
		);
		return res.send({
			status: "reachable",
			dashboard,
			running: worker.running === true,
			dry_run: worker.dryRun === true,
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
		});
	} catch {
		return res.send({ status: "unavailable", dashboard });
	}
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
