import assert from "node:assert/strict";
import { mkdir, mkdtemp, readFile, rm, utimes, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { carpStatusMonitor, vrrpControl } from "../lib/vrrp.js";

test("CARP email reports role changes, maintenance and loss of status without repeating alerts", async () => {
	const ready = (role, extra) => ({ status: "ready", role, ...extra });
	const states = [
		ready("BACKUP"),
		ready("BACKUP", { priority: 175 }),
		ready("MASTER"),
		ready("FAULT", { maintenance: true }),
		{ status: "unavailable" },
		{ status: "unavailable" },
		ready("BACKUP"),
	];
	const notifications = [];
	const check = carpStatusMonitor(
		async () => states.shift(),
		async (...change) => notifications.push(change),
	);
	while (states.length) await check();
	assert.deepEqual(notifications, [
		["BACKUP", "MASTER"],
		["MASTER", "MAINTENANCE"],
		["MAINTENANCE", "UNAVAILABLE"],
		["UNAVAILABLE", "BACKUP"],
	]);
});

test("VRRP reports Keepalived priority independently from the requested priority", async (t) => {
	const root = await mkdtemp(join(tmpdir(), "npm-vrrp-"));
	t.after(() => rm(root, { recursive: true, force: true }));
	const commandDir = join(root, "control");
	const statusDir = join(root, "status");
	await Promise.all([mkdir(commandDir), mkdir(statusDir)]);
	const offset = join(commandDir, "priority-offset");
	const state = join(statusDir, "state");
	const heartbeat = join(statusDir, "heartbeat");
	await Promise.all([writeFile(offset, "0\n"), writeFile(state, "BACKUP 100\n"), writeFile(heartbeat, "")]);

	const control = vrrpControl(commandDir, statusDir, 100);
	await control.setPriority(160);
	assert.equal(await readFile(offset, "utf8"), "60\n");
	assert.deepEqual(await control.status(), {
		status: "ready",
		role: "BACKUP",
		priority: 160,
		maintenance: false,
		effective_priority: 100,
		base_priority: 100,
	});

	await writeFile(state, "MASTER 160\n");
	assert.equal((await control.status()).role, "MASTER");
	assert.equal((await control.status()).effective_priority, 160);
	await control.setPriority(100);
	assert.equal(await readFile(offset, "utf8"), "0\n");
	await assert.rejects(control.setPriority(255), RangeError);
	assert.equal(await readFile(offset, "utf8"), "0\n");

	await control.setMaintenance(true);
	assert.equal(await readFile(offset, "utf8"), "-254\n");
	assert.equal((await control.status()).maintenance, true);
	assert.equal((await control.status()).priority, null);
	await writeFile(state, "FAULT 100\n");
	assert.equal((await control.status()).role, "FAULT");

	await utimes(heartbeat, 0, 0);
	assert.deepEqual(await control.status(), { status: "unavailable", maintenance: true });
	await control.setMaintenance(false);
	assert.equal(await readFile(offset, "utf8"), "0\n");
	assert.deepEqual(await control.status(), { status: "unavailable", maintenance: false });
});
