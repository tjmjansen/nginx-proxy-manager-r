import assert from "node:assert/strict";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { tlsPolicySettings } from "../lib/tls-policy.js";
import apiValidator from "../lib/validator/api.js";
import { getCompiledSchema, getValidationSchema } from "../schema/index.js";

const automatic = { minimum_version: "TLSv1.2", key_exchange: "auto" };
const required = { minimum_version: "TLSv1.3", key_exchange: "hybrid-required" };

test("TLS policy persists, restores defaults and rolls back a failed nginx reload", async (t) => {
	const directory = await mkdtemp(join(tmpdir(), "npm-tls-"));
	t.after(() => rm(directory, { recursive: true, force: true }));
	const path = join(directory, "tls-policy.conf");
	let fail = false;
	let reloads = 0;
	const settings = tlsPolicySettings(path, async () => {
		reloads++;
		if (fail) throw new Error("Nginx rejected the policy");
	});
	assert.deepEqual(await settings.get(), automatic);
	await assert.rejects(
		settings.update({ ...automatic, key_exchange: "auto; include /tmp/evil;" }),
		/Invalid TLS policy/,
	);
	assert.deepEqual(await settings.update(automatic), automatic);
	assert.equal(reloads, 0);
	fail = true;
	await assert.rejects(settings.update(required), /Nginx rejected/);
	await assert.rejects(readFile(path), { code: "ENOENT" });
	fail = false;
	assert.deepEqual(await settings.update(required), required);
	assert.equal(await readFile(path, "utf8"), "ssl_protocols TLSv1.3;\nssl_ecdh_curve X25519MLKEM768;\n");
	assert.deepEqual(await tlsPolicySettings(path, async () => {}).get(), required);
	fail = true;
	await assert.rejects(settings.update(automatic), /Nginx rejected/);
	assert.deepEqual(await settings.get(), required);
	fail = false;
	await settings.update({ minimum_version: "TLSv1.3", key_exchange: "classical" });
	assert.match(await readFile(path, "utf8"), /ssl_ecdh_curve X25519:prime256v1:/);
	await settings.update(automatic);
	assert.equal(await readFile(path, "utf8"), "");
	assert.deepEqual(await settings.get(), automatic);
});

test("TLS policy schema rejects unsafe values and requires TLS 1.3 with hybrid-only key exchange", async () => {
	await getCompiledSchema();
	const schema = getValidationSchema("/settings/tls", "put");
	await apiValidator(schema, automatic);
	await apiValidator(schema, required);
	for (const invalid of [
		{ ...automatic, key_exchange: "hybrid-required" },
		{ ...automatic, minimum_version: "TLSv1.1" },
		{ ...automatic, key_exchange: "auto; include /tmp/evil;" },
		{ ...automatic, extra: true },
		{ minimum_version: "TLSv1.3" },
	]) {
		await assert.rejects(apiValidator(schema, invalid));
	}
});
