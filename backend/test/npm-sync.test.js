import assert from "node:assert/strict";
import test from "node:test";
import { getNpmSyncConfig } from "../lib/npm-sync.js";

const urls = {
	NPM_SYNC_URL: "http://npm-sync:8080",
	NPM_SYNC_DASHBOARD_URL: "https://sync.example.com",
};

test("NPM Sync defaults to disabled and ignores configured endpoints when switched off", () => {
	const disabled = { enabled: false, workerUrl: null, dashboard: null };
	assert.deepEqual(getNpmSyncConfig(urls), disabled);
	assert.deepEqual(getNpmSyncConfig({ ...urls, NPM_SYNC_ENABLED: "false" }), disabled);
});

test("enabling NPM Sync makes the configured endpoints available to the integration", () => {
	assert.deepEqual(getNpmSyncConfig({ ...urls, NPM_SYNC_ENABLED: "true" }), {
		enabled: true,
		workerUrl: new URL(urls.NPM_SYNC_URL),
		dashboard: "https://sync.example.com/",
	});
	assert.deepEqual(getNpmSyncConfig({ NPM_SYNC_ENABLED: "true" }), {
		enabled: true,
		workerUrl: new URL("http://127.0.0.1:8080"),
		dashboard: null,
	});
});
