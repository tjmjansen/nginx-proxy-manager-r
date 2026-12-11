import express from "express";
import upstreamServices from "../../internal/upstream-service.js";
import errs from "../../lib/error.js";
import jwtdecode from "../../lib/express/jwt-decode.js";
import { upstreamIdPattern } from "../../lib/upstream-service.js";
import apiValidator from "../../lib/validator/api.js";
import { getValidationSchema } from "../../schema/index.js";

const collection = "/nginx/upstream-services";
const item = `${collection}/{serviceID}`;
const router = express.Router({ caseSensitive: true, strict: true });

router.use(jwtdecode());
router.use((_, res, next) => {
	if (!res.locals.access.isAdmin()) {
		throw new errs.PermissionError();
	}
	next();
});

router.param("serviceID", (_, __, next, id) => {
	if (id.length !== 36 || !upstreamIdPattern.test(id)) {
		throw new errs.ValidationError("Invalid upstream service ID");
	}
	next();
});

router.get("/", async (_, res) => res.send(await upstreamServices.list(res.locals.access)));
router.post("/", async (req, res) => {
	const service = await apiValidator(getValidationSchema(collection, "post"), req.body);
	res.status(201).send(await upstreamServices.save(res.locals.access, service));
});
router.put("/:serviceID", async (req, res) => {
	const service = await apiValidator(getValidationSchema(item, "put"), req.body);
	res.send(await upstreamServices.save(res.locals.access, service, req.params.serviceID));
});
router.delete("/:serviceID", async (req, res) => {
	await upstreamServices.remove(res.locals.access, req.params.serviceID);
	res.send(true);
});

export default router;
