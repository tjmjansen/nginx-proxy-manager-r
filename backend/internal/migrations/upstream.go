package migrations

import (
	"database/sql"
	"fmt"
)

// validateLegacyUpstreamSchema checks the known fork migration before marking
// its Go equivalent as applied. A recorded but incomplete Knex migration must
// not silently bypass the new schema, nor should an upgrade change any rows.
func validateLegacyUpstreamSchema(db *sql.DB, engine string) error {
	rows, err := db.Query(`SELECT id, name, scheme, zone_kb, connect_timeout, retry_on, servers
		FROM upstream_service WHERE 1 = 0`)
	if err != nil {
		return fmt.Errorf("legacy upstream services table is incomplete: %w", err)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	var index, foreignKey string
	switch engine {
	case "mysql":
		index = `SELECT COUNT(*) FROM information_schema.statistics
			WHERE table_schema = DATABASE() AND table_name = 'proxy_host'
			AND index_name = 'proxy_host_upstream_service_id_index'
			AND column_name = 'upstream_service_id' AND seq_in_index = 1`
		foreignKey = `SELECT COUNT(*) FROM information_schema.key_column_usage
			WHERE table_schema = DATABASE() AND table_name = 'proxy_host'
			AND column_name = 'upstream_service_id' AND referenced_table_schema = DATABASE()
			AND referenced_table_name = 'upstream_service' AND referenced_column_name = 'id'`
	case enginePostgres:
		index = `SELECT COUNT(*) FROM pg_indexes WHERE schemaname = current_schema()
			AND tablename = 'proxy_host' AND indexname = 'proxy_host_upstream_service_id_index'`
		foreignKey = `SELECT COUNT(*) FROM information_schema.key_column_usage k
			JOIN information_schema.constraint_column_usage c USING (constraint_catalog, constraint_schema, constraint_name)
			WHERE k.table_schema = current_schema() AND k.table_name = 'proxy_host'
			AND k.column_name = 'upstream_service_id' AND c.table_schema = current_schema()
			AND c.table_name = 'upstream_service' AND c.column_name = 'id'`
	default:
		index = `SELECT COUNT(*) FROM pragma_index_list('proxy_host') i
			JOIN pragma_index_info(i.name) c WHERE i.name = 'proxy_host_upstream_service_id_index'
			AND c.name = 'upstream_service_id' AND c.seqno = 0`
		foreignKey = `SELECT COUNT(*) FROM pragma_foreign_key_list('proxy_host')
			WHERE "table" = 'upstream_service' AND "from" = 'upstream_service_id' AND "to" = 'id'`
	}
	for _, check := range []struct {
		query string
		name  string
	}{
		{index, "index"},
		{foreignKey, "foreign key"},
	} {
		var count int
		if err := db.QueryRow(check.query).Scan(&count); err != nil {
			return fmt.Errorf("could not check legacy upstream services %s: %w", check.name, err)
		}
		if count == 0 {
			return fmt.Errorf("legacy upstream services %s is missing", check.name)
		}
	}
	var orphans int
	if err := db.QueryRow(`SELECT COUNT(*) FROM proxy_host p LEFT JOIN upstream_service u
		ON p.upstream_service_id = u.id WHERE p.upstream_service_id IS NOT NULL AND u.id IS NULL`).Scan(&orphans); err != nil {
		return fmt.Errorf("could not check legacy upstream service references: %w", err)
	}
	if orphans > 0 {
		return fmt.Errorf("legacy database has %d proxy hosts referencing missing upstream services", orphans)
	}
	return nil
}
