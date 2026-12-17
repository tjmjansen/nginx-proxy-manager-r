import { execFile } from "node:child_process";
import { randomUUID } from "node:crypto";
import { readFile, rename, stat, unlink, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { setInterval } from "node:timers/promises";
import { promisify } from "node:util";
import { global as logger } from "../logger.js";

const execFileAsync = promisify(execFile);

const roles = new Set(["MASTER", "BACKUP", "FAULT", "STOP", "DELETED"]);
const heartbeatMaxAge = 10000;
// With weight 1, Keepalived treats tracked values below -253 as a fault.
const maintenanceOffset = -254;

export function isVrrpPriority(value) {
	return Number.isInteger(value) && value >= 1 && value <= 254;
}

export function vrrpControlFromEnv() {
	const basePriority = Number(process.env.NPM_VRRP_BASE_PRIORITY);
	return process.env.NPM_VRRP_ENABLED === "true" && isVrrpPriority(basePriority)
		? vrrpControl("/run/npm-vrrp-control", "/run/npm-vrrp-status", basePriority)
		: null;
}

export function carpStatusMonitor(read, notify) {
	let previous;
	return async () => {
		const status = await read();
		const current = status.maintenance ? "MAINTENANCE" : (status.role ?? "UNAVAILABLE");
		const before = previous;
		previous = current;
		if (before && before !== current) await notify(before, current);
	};
}

export async function watchCarpEmail(signal) {
	const control = vrrpControlFromEnv();
	if (!control || !process.env.NPM_SMTP_HOST?.trim()) return;

	const check = carpStatusMonitor(control.status, (before, current) =>
		execFileAsync("/usr/local/bin/npm-sync", ["notify-carp", before, current], { signal, timeout: 12000 }),
	);
	try {
		for await (const _ of setInterval(5000, undefined, { signal, ref: false })) {
			try {
				await check();
			} catch (error) {
				if (!signal.aborted)
					logger.warn("CARP status notification failed", error.stderr?.trim() || error.message);
			}
		}
	} catch (error) {
		if (error.name !== "AbortError") logger.error("CARP status monitoring stopped", error.message);
	}
}

export function vrrpControl(commandDir, statusDir, basePriority) {
	const offsetFile = join(commandDir, "priority-offset");

	async function status() {
		let maintenance = false;
		try {
			const rawOffset = (await readFile(offsetFile, "utf8")).trim();
			const offset = Number(rawOffset);
			maintenance = offset === maintenanceOffset;
			const [state, heartbeat] = await Promise.all([
				readFile(join(statusDir, "state"), "utf8"),
				stat(join(statusDir, "heartbeat")),
			]);
			const [role, reported] = state.trim().split(" ");
			const effectivePriority = Number(reported);
			const priority = maintenance ? null : basePriority + offset;
			if (
				!roles.has(role) ||
				Date.now() - heartbeat.mtimeMs > heartbeatMaxAge ||
				!/^-?\d+$/.test(rawOffset) ||
				(!maintenance && !isVrrpPriority(priority))
			) {
				return { status: "unavailable", maintenance };
			}
			return {
				status: "ready",
				role,
				priority,
				maintenance,
				effective_priority: isVrrpPriority(effectivePriority) ? effectivePriority : null,
				base_priority: basePriority,
			};
		} catch (error) {
			if (error.code === "ENOENT") {
				return { status: "unavailable", maintenance };
			}
			throw error;
		}
	}

	async function writeOffset(offset) {
		const tempFile = join(commandDir, `.priority-${randomUUID()}`);
		await writeFile(tempFile, `${offset}\n`, { flag: "wx", mode: 0o644 });
		try {
			await rename(tempFile, offsetFile);
		} catch (error) {
			await unlink(tempFile).catch(() => {});
			throw error;
		}
	}

	async function setPriority(priority) {
		if (!isVrrpPriority(priority)) {
			throw new RangeError("VRRP priority must be an integer from 1 to 254");
		}
		await writeOffset(priority - basePriority);
	}

	async function setMaintenance(maintenance) {
		await writeOffset(maintenance ? maintenanceOffset : 0);
	}

	return { status, setPriority, setMaintenance };
}
