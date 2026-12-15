import assert from "node:assert/strict";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { assertHostRenderable, patterns } from "../lib/nginx-values.js";
import { serverHeaderSettings } from "../lib/server-headers.js";
import utils from "../lib/utils.js";
import apiValidator from "../lib/validator/api.js";
import { getCompiledSchema, getValidationSchema } from "../schema/index.js";

test("response header settings persist independently and roll back when Nginx rejects them", async (t) => {
	const directory = await mkdtemp(join(tmpdir(), "npm-headers-"));
	t.after(() => rm(directory, { recursive: true, force: true }));
	const config = join(directory, "server-headers.conf");
	const loaded = [];
	let reject = false;
	const settings = serverHeaderSettings(config, async () => {
		if (reject) throw new Error("Nginx rejected the file");
		loaded.push(await readFile(config, "utf8"));
	});

	assert.deepEqual(await settings.get(), { server: true, x_served_by: false, x_request_id: false, nosniff: false });
	await settings.update({ server: true, x_served_by: true });
	await settings.update({ server: false, x_served_by: true, x_request_id: true });
	await settings.update({ server: false, x_served_by: false, nosniff: true });
	const requestId = 'more_set_input_headers "X-Request-ID: $request_id";\nmore_set_headers "X-Request-ID: $request_id";\n';
	assert.deepEqual(loaded, [
		'more_set_headers "X-Served-By: $npm_served_by";\n',
		'more_clear_headers Server;\nmore_set_headers "X-Served-By: $npm_served_by";\n' + requestId,
		'more_clear_headers Server;\n' + requestId + 'more_set_headers "X-Content-Type-Options: nosniff";\n',
	]);

	reject = true;
	await assert.rejects(settings.update({ server: true, x_served_by: true }), /Nginx rejected/);
	assert.deepEqual(await settings.get(), { server: false, x_served_by: false, x_request_id: true, nosniff: true });
	assert.equal(await readFile(config, "utf8"), loaded.at(-1));
});

test("proxy hosts accept a single-line report-only policy and emit it only when set", async () => {
	await getCompiledSchema();
	const create = getValidationSchema("/nginx/proxy-hosts", "post");
	const update = getValidationSchema("/nginx/proxy-hosts/{hostID}", "put");
	assert.equal(create.properties.meta.properties.csp_report_only.pattern, patterns.cspReportOnly);
	assert.equal(update.properties.meta.properties.csp_report_only.pattern, patterns.cspReportOnly);
	const policy = "default-src 'self'; report-uri /csp-report";
	const host = { domain_names: ["example.test"], forward_scheme: "http", forward_host: "backend", forward_port: 80 };
	const meta = { csp_report_only: policy };
	await apiValidator(create, { ...host, meta });
	await apiValidator(update, { meta });
	for (const invalid of ["line\n", '$example', '"', '\\']) {
		await assert.rejects(apiValidator(update, { meta: { csp_report_only: invalid } }), /csp_report_only/);
		assert.throws(
			() => assertHostRenderable("proxy_host", { ...host, meta: { csp_report_only: invalid } }),
			/Content-Security-Policy-Report-Only/,
		);
	}
	const template = await readFile(new URL("../templates/proxy_host.conf", import.meta.url), "utf8");
	const render = (meta) => utils.getRenderEngine().parseAndRender(template, { ...host, enabled: true, meta });
	assert.ok((await render(meta)).includes(`more_set_headers -a "Content-Security-Policy-Report-Only: ${policy}";`));
	assert.doesNotMatch(await render({}), /Content-Security-Policy-Report-Only:/);
});
