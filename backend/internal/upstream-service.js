import { randomUUID } from "node:crypto";
import { readFile, rename, rm, writeFile } from "node:fs/promises";
import errs from "../lib/error.js";
import {
	getUpstreamName,
	isDefaultProxyLocation,
	renderUpstreamLocation,
	renderUpstreamService,
	upstreamIdPattern,
} from "../lib/upstream-service.js";
import ProxyHost from "../models/proxy_host.js";
import UpstreamService from "../models/upstream_service.js";
import nginx from "./nginx.js";

let pendingMutation = Promise.resolve();

export function withUpstreamMutation(operation) {
	const result = pendingMutation.then(operation);
	pendingMutation = result.catch(() => {});
	return result;
}

async function writeConfig(path, config) {
	if (config === null) {
		await rm(path, { force: true });
		return;
	}
	const stagingPath = `${path}.${randomUUID()}.tmp`;
	try {
		await writeFile(stagingPath, config, { flag: "wx" });
		await rename(stagingPath, path);
	} finally {
		await rm(stagingPath, { force: true });
	}
}

async function applyConfig(id, config, persist) {
	const base = `/data/nginx/upstream_service/${getUpstreamName(id)}`;
	const files = await Promise.all(
		Object.entries(config).map(async ([extension, content]) => {
			const path = `${base}.${extension}`;
			const previous = await readFile(path, "utf8").catch((err) => {
				if (err.code === "ENOENT") {
					return null;
				}
				throw err;
			});
			return { path, previous, content };
		}),
	);
	const changes = files.filter(({ previous, content }) => previous !== content);
	const applied = [];
	try {
		await UpstreamService.transaction(async (trx) => {
			await persist(trx);
			if (!changes.length) {
				return;
			}
			try {
				await nginx.test();
				for (const change of changes) {
					await writeConfig(change.path, change.content);
					applied.push(change);
				}
				await nginx.reload();
			} catch (err) {
				throw new errs.ConfigurationError("Nginx rejected the upstream configuration. Check the nginx error log.", err);
			}
		});
	} catch (err) {
		for (const { path, previous } of applied) {
			await writeConfig(path, previous);
		}
		if (applied.length) {
			await nginx.reload();
		}
		throw err;
	}
}

function assertAdmin(access) {
	if (!access.isAdmin()) {
		throw new errs.PermissionError();
	}
}

export async function assertProxyTarget(access, payload, existing) {
	const oldId = existing?.upstream_service_id ?? null;
	const newId = payload.upstream_service_id === undefined ? oldId : payload.upstream_service_id;
	if (newId !== oldId) {
		assertAdmin(access);
		if (!newId && !(payload.forward_host && payload.forward_port && payload.forward_scheme)) {
			throw new errs.ValidationError("Provide the scheme, host and port when switching to a single backend");
		}
	}
	const locations = payload.locations ?? existing?.locations ?? [];
	const advanced = payload.advanced_config ?? existing?.advanced_config ?? "";
	if (
		nginx.advancedConfigHasDefaultLocation(advanced) &&
		(newId || locations.some(({ path }) => isDefaultProxyLocation(path)))
	) {
		throw new errs.ValidationError("Remove the Advanced location / before using an upstream service or a custom location for /");
	}

	const previousLocations = new Map((existing?.locations ?? []).map((location) => [location.path, location.upstream_service_id]));
	const ids = new Set(newId ? [newId] : []);
	for (const location of locations) {
		const id = location.upstream_service_id ?? null;
		if (id !== (previousLocations.get(location.path) ?? null)) {
			assertAdmin(access);
		}
		if (id) ids.add(id);
	}
	if (ids.size) {
		if ([...ids].some((id) => !upstreamIdPattern.test(id))) {
			throw new errs.ValidationError("Unknown upstream service");
		}
		const services = await UpstreamService.query().select("id").whereIn("id", [...ids]);
		if (services.length !== ids.size) {
			throw new errs.ValidationError("Unknown upstream service");
		}
	}
}

export default {
	list(access) {
		assertAdmin(access);
		return UpstreamService.query().orderBy("name").orderBy("id");
	},

	save(access, data, id = randomUUID()) {
		assertAdmin(access);
		return withUpstreamMutation(async () => {
			const service = { ...data, id };
			let conf;
			try {
				conf = renderUpstreamService(service);
			} catch (err) {
				throw new errs.ValidationError(err.message);
			}
			const previous = await UpstreamService.query().findById(id);
			await applyConfig(id, { conf, location: renderUpstreamLocation(service) }, (trx) =>
				previous ? UpstreamService.query(trx).patchAndFetchById(id, service) : UpstreamService.query(trx).insert(service),
			);
			return service;
		});
	},

	remove(access, id) {
		assertAdmin(access);
		return withUpstreamMutation(async () => {
			if (!upstreamIdPattern.test(id) || !(await UpstreamService.query().findById(id))) {
				throw new errs.ItemNotFoundError();
			}
			await applyConfig(id, { conf: null, location: null }, async (trx) => {
				const hosts = await ProxyHost.query(trx).select("upstream_service_id", "locations").where({ is_deleted: 0 });
				if (hosts.some((host) => host.upstream_service_id === id ||
					host.locations?.some((location) => location.upstream_service_id === id))) {
					const err = new errs.ValidationError("This upstream service is used by a proxy host");
					err.status = 409;
					throw err;
				}
				await ProxyHost.query(trx)
					.where({ upstream_service_id: id, is_deleted: 1 })
					.patch({ upstream_service_id: null });
				await UpstreamService.query(trx).deleteById(id);
			});
		});
	},
};
