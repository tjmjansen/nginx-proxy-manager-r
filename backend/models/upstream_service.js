import { Model } from "objection";
import db from "../db.js";

Model.knex(db());

export default class UpstreamService extends Model {
	static get tableName() {
		return "upstream_service";
	}

	static get jsonAttributes() {
		return ["retry_on", "servers"];
	}
}
