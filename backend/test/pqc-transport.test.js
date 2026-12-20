import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import test from "node:test";

const target = process.env.NPM_PQC_TEST_TARGET;
const serverName = process.env.NPM_PQC_TEST_SERVERNAME;
const skip = !target || !serverName ? "Set NPM_PQC_TEST_TARGET and NPM_PQC_TEST_SERVERNAME" : false;

// Test a running nginx listener using OpenSSL from the NPM image, rather than
// assuming that a supported OpenSSL version implies a successful handshake.
function handshake(groups) {
	const args = ["s_client", "-connect", target, "-servername", serverName, "-tls1_3", "-brief"];
	if (groups) args.push("-groups", groups);
	const result = spawnSync("openssl", args, { encoding: "utf8", input: "", timeout: 10000 });
	if (result.error) throw result.error;
	const output = `${result.stdout}\n${result.stderr}`;
	assert.equal(result.status, 0, output);
	assert.match(output, /Protocol version: TLSv1\.3\b/);
	return output;
}

test("TLS 1.3 negotiates a hybrid post-quantum group by default", { skip }, () => {
	assert.match(handshake(), /(?:Negotiated TLS1\.3 group|Peer Temp Key):\s*X25519MLKEM768\b/i);
});

test("TLS 1.3 accepts a client offering only X25519MLKEM768", { skip }, () => {
	assert.match(handshake("X25519MLKEM768"), /(?:Negotiated TLS1\.3 group|Peer Temp Key):\s*X25519MLKEM768\b/i);
});

test("TLS 1.3 still accepts a classical X25519-only client", { skip }, () => {
	assert.match(handshake("X25519"), /(?:Negotiated TLS1\.3 group|Peer Temp Key):\s*X25519\b/i);
});
