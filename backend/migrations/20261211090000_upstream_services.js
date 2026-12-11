export async function up(knex) {
	await knex.schema.createTable("upstream_service", (table) => {
		table.string("id", 36).primary();
		table.string("name", 100).notNullable();
		table.string("scheme", 5).notNullable();
		table.integer("zone_kb").notNullable();
		table.integer("connect_timeout").notNullable();
		table.text("retry_on").notNullable();
		table.text("servers").notNullable();
	});

	await knex.schema.alterTable("proxy_host", (table) => {
		table.string("upstream_service_id", 36).references("id").inTable("upstream_service");
		table.index("upstream_service_id");
	});
}

export async function down(knex) {
	await knex.schema.alterTable("proxy_host", (table) => {
		table.dropForeign("upstream_service_id");
		table.dropIndex("upstream_service_id");
		table.dropColumn("upstream_service_id");
	});
	await knex.schema.dropTable("upstream_service");
}
