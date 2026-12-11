import { randomUUID } from "node:crypto";
import { readFile, rename, stat, unlink, writeFile } from "node:fs/promises";
import { join } from "node:path";

const roles = new Set(["MASTER", "BACKUP", "FAULT", "STOP", "DELETED"]);
const heartbeatMaxAge = 10000;
// With weight 1, Keepalived treats tracked values below -253 as a fault.
const maintenanceOffset = -254;

export function isVrrpPriority(value) {
	return Number.isInteger(value) && value >= 1 && value <= 254;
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
