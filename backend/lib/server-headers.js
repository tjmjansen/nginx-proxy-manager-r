import { randomUUID } from "node:crypto";
import { readFile, rename, rm, writeFile } from "node:fs/promises";

const hideServer = "more_clear_headers Server;";
const showServedBy = 'more_set_headers "X-Served-By: $npm_served_by";';
const showRequestId = 'more_set_headers "X-Request-ID: $request_id";';
const forwardRequestId = 'more_set_input_headers "X-Request-ID: $request_id";';
const setNosniff = 'more_set_headers "X-Content-Type-Options: nosniff";';

function parse(config) {
	return {
		server: !config.includes(hideServer),
		x_served_by: config.includes(showServedBy),
		x_request_id: config.includes(showRequestId),
		nosniff: config.includes(setNosniff),
	};
}

export function serverHeaderSettings(path, reload) {
	let pending = Promise.resolve();

	async function read() {
		try {
			return await readFile(path, "utf8");
		} catch (error) {
			if (error.code === "ENOENT") return "";
			throw error;
		}
	}

	async function write(config) {
		const temporary = `${path}.${randomUUID()}.tmp`;
		await writeFile(temporary, config, { flag: "wx" });
		try {
			await rename(temporary, path);
		} catch (error) {
			await rm(temporary, { force: true });
			throw error;
		}
	}

	return {
		async get() {
			await pending;
			return parse(await read());
		},
		update(settings) {
			const update = pending.then(async () => {
				const previous = await read();
				const current = parse(previous);
				const updated = {
					server: settings.server,
					x_served_by: settings.x_served_by,
					x_request_id: settings.x_request_id ?? current.x_request_id,
					nosniff: settings.nosniff ?? current.nosniff,
				};
				const directives = [
					updated.server ? "" : hideServer,
					updated.x_served_by ? showServedBy : "",
					updated.x_request_id ? forwardRequestId : "",
					updated.x_request_id ? showRequestId : "",
					updated.nosniff ? setNosniff : "",
				];
				const config = directives.filter(Boolean).join("\n");
				const next = config ? `${config}\n` : "";
				if (previous === next) return updated;

				await write(next);
				try {
					await reload();
				} catch (error) {
					await write(previous);
					throw error;
				}
				return updated;
			});
			pending = update.catch(() => {});
			return update;
		},
	};
}
