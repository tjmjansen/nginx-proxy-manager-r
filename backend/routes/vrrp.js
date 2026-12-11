import express from "express";
import errs from "../lib/error.js";
import jwtdecode from "../lib/express/jwt-decode.js";
import { isVrrpPriority, vrrpControl } from "../lib/vrrp.js";

const router = express.Router({ caseSensitive: true, strict: true });

router.use(jwtdecode());
router.use((_, res, next) => {
	if (!res.locals.access.isAdmin()) {
		throw new errs.PermissionError();
	}
	next();
});

const enabled = process.env.NPM_VRRP_ENABLED === "true";
const basePriority = Number(process.env.NPM_VRRP_BASE_PRIORITY);
const control =
	enabled && isVrrpPriority(basePriority)
		? vrrpControl("/run/npm-vrrp-control", "/run/npm-vrrp-status", basePriority)
		: null;

router.get("/", async (_, res) => {
	res.send(control ? await control.status() : { status: enabled ? "unavailable" : "disabled" });
});

router.put("/priority", async (req, res) => {
	const { priority } = req.body ?? {};
	if (!isVrrpPriority(priority)) {
		throw new errs.ValidationError("VRRP priority must be an integer from 1 to 254");
	}

	const current = await control?.status();
	if (current?.status !== "ready" || current.maintenance || !["MASTER", "BACKUP"].includes(current.role)) {
		return res.status(503).send({ error: { message: "vrrp.unavailable" } });
	}
	await control.setPriority(priority);
	return res.send({ priority });
});

router.put("/maintenance", async (req, res) => {
	const { maintenance } = req.body ?? {};
	if (typeof maintenance !== "boolean") {
		throw new errs.ValidationError("VRRP maintenance must be a boolean");
	}

	const current = await control?.status();
	if (!current || (maintenance && current.status !== "ready")) {
		return res.status(503).send({ error: { message: "vrrp.unavailable" } });
	}
	if (current.maintenance !== maintenance) {
		await control.setMaintenance(maintenance);
	}
	return res.send({ maintenance });
});

export default router;
