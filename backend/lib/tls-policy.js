import { randomUUID } from "node:crypto";
import { readFile, rename, rm, writeFile } from "node:fs/promises";
import errs from "./error.js";

const protocols = {
	"TLSv1.2": "ssl_protocols TLSv1.2 TLSv1.3;",
	"TLSv1.3": "ssl_protocols TLSv1.3;",
};
const groups = {
	auto: "",
	classical: "ssl_ecdh_curve X25519:prime256v1:secp384r1:secp521r1:X448:ffdhe2048:ffdhe3072;",
	"hybrid-required": "ssl_ecdh_curve X25519MLKEM768;",
};

function render({ minimum_version, key_exchange }) {
	if (!Object.hasOwn(protocols, minimum_version) || !Object.hasOwn(groups, key_exchange)) {
		throw new errs.ValidationError("Invalid TLS policy");
	}
	if (key_exchange === "hybrid-required" && minimum_version !== "TLSv1.3") {
		throw new errs.ValidationError("Required hybrid key exchange requires TLS 1.3");
	}
	// An empty file preserves Nginx's defaults, including custom global settings.
	if (minimum_version === "TLSv1.2" && key_exchange === "auto") return "";
	return [protocols[minimum_version], groups[key_exchange]].filter(Boolean).join("\n") + "\n";
}

function parse(config) {
	for (const minimum_version of Object.keys(protocols)) {
		for (const key_exchange of Object.keys(groups)) {
			if (key_exchange === "hybrid-required" && minimum_version === "TLSv1.2") continue;
			const policy = { minimum_version, key_exchange };
			if (config === render(policy)) return policy;
		}
	}
	throw new errs.ValidationError("Unrecognized TLS policy file");
}

export function tlsPolicySettings(path, reload) {
	let pending = Promise.resolve();
	async function read() {
		try {
			return await readFile(path, "utf8");
		} catch (error) {
			if (error.code === "ENOENT") return null;
			throw error;
		}
	}
	async function write(config) {
		if (config === null) {
			await rm(path, { force: true });
			return;
		}
		const temporary = `${path}.${randomUUID()}.tmp`;
		await writeFile(temporary, config, { flag: "wx" });
		try {
			await rename(temporary, path);
		} finally {
			await rm(temporary, { force: true });
		}
	}
	return {
		async get() {
			await pending;
			return parse((await read()) ?? "");
		},
		update(policy) {
			const update = pending.then(async () => {
				const next = render(policy);
				const previous = await read();
				if (next === (previous ?? "")) return parse(next);
				await write(next);
				try {
					await reload();
				} catch {
					await write(previous);
					throw new errs.ValidationError(
						"Nginx rejected the TLS policy. The previous policy has been restored.",
					);
				}
				return parse(next);
			});
			pending = update.catch(() => {});
			return update;
		},
	};
}
