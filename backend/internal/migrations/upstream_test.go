package migrations

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"npm/internal/database"
	"npm/internal/model"
)

const (
	upstreamID  = "11111111-2222-4333-8444-555555555555"
	upstreamDDL = `CREATE TABLE upstream_service (id varchar(36) NOT NULL PRIMARY KEY,
		name varchar(100) NOT NULL, scheme varchar(5) NOT NULL, zone_kb integer NOT NULL,
		connect_timeout integer NOT NULL, retry_on text NOT NULL, servers text NOT NULL)`
	upstreamLinkDDL  = `ALTER TABLE proxy_host ADD COLUMN upstream_service_id varchar(36)
		REFERENCES upstream_service(id)`
	upstreamIndexDDL = `CREATE INDEX proxy_host_upstream_service_id_index ON proxy_host(upstream_service_id)`
)

func execSQL(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func recordUpstreamMigration(t *testing.T, db *sql.DB) {
	t.Helper()
	execSQL(t, db, "INSERT INTO migrations (name, batch) VALUES (?, 2)", knexUpstreamMigration+".js")
}

func loadForkFixture(t *testing.T, db *sql.DB) {
	t.Helper()
	loadFixture(t, db, "knex_complete.sql")
	for _, query := range []string{upstreamDDL, upstreamLinkDDL, upstreamIndexDDL} {
		execSQL(t, db, query)
	}
	recordUpstreamMigration(t, db)
}

func TestUpgradeFromForkPreservesUpstreamServicesAndHosts(t *testing.T) {
	db := open(t)
	loadForkFixture(t, db)
	const retry = `["error","http_502"]`
	const servers = `[{"address":"backend.example","port":8080,"max_fails":1,"fail_timeout":10,"backup":false}]`
	locations := `[{"path":"/api","upstream_service_id":"` + upstreamID + `"}]`
	execSQL(t, db, `INSERT INTO upstream_service (id, name, scheme, zone_kb, connect_timeout, retry_on, servers)
		VALUES (?, 'Test service', 'http', 64, 5, ?, ?)`, upstreamID, retry, servers)
	execSQL(t, db, `INSERT INTO proxy_host (id, created_on, modified_on, owner_user_id, domain_names, forward_host,
		forward_port, meta, locations, upstream_service_id) VALUES
		(1, '2026-12-01 10:00:00', '2026-12-01 10:00:00', 1, '["example.test"]', '127.0.0.1', 80, '{}', ?, ?)`,
		locations, upstreamID)
	for range 2 {
		if err := Up(); err != nil {
			t.Fatal(err)
		}
	}
	if got := history(t, db); !slices.Equal(got, []int64{20261221000000, lastBaselineVersion, upstreamVersion}) {
		t.Fatalf("history = %v", got)
	}
	var gotRetry, gotServers, gotLink, gotLocations string
	if err := db.QueryRow("SELECT retry_on, servers FROM upstream_service WHERE id = ?", upstreamID).
		Scan(&gotRetry, &gotServers); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT upstream_service_id, locations FROM proxy_host WHERE id = 1").
		Scan(&gotLink, &gotLocations); err != nil {
		t.Fatal(err)
	}
	if gotRetry != retry || gotServers != servers || gotLink != upstreamID || gotLocations != locations {
		t.Fatal("upstream service or proxy host data changed during upgrade")
	}
	var service model.UpstreamService
	if err := database.DB().First(&service, "id = ?", upstreamID).Error; err != nil {
		t.Fatal(err)
	}
	if service.ID != upstreamID || !slices.Equal([]string(service.RetryOn), []string{"error", "http_502"}) ||
		len(service.Servers) != 1 || service.Servers[0].Address != "backend.example" || service.Servers[0].Port != 8080 {
		t.Fatalf("legacy JSON not decoded by GORM: %+v", service)
	}
	if err := validateLegacyUpstreamSchema(db, "sqlite"); err != nil {
		t.Fatal(err)
	}
	if err := up(db, "sqlite", withLater(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("SELECT later_col FROM proxy_host"); err != nil {
		t.Fatalf("later migration did not run: %v", err)
	}
}

func TestUpgradeExistingStandardV3CreatesUpstreamSchema(t *testing.T) {
	db := open(t)
	before := withLater(t)
	delete(before, "20991231000000_later.yml")
	delete(before, "20261230000000_upstream_services.yml")
	if err := up(db, "sqlite", before); err != nil {
		t.Fatal(err)
	}
	if got := history(t, db); !slices.Equal(got, []int64{20261221000000, lastBaselineVersion}) {
		t.Fatalf("history = %v", got)
	}
	if err := Up(); err != nil {
		t.Fatal(err)
	}
	if err := validateLegacyUpstreamSchema(db, "sqlite"); err != nil {
		t.Fatal(err)
	}
	if got := history(t, db); !slices.Equal(got, []int64{20261221000000, lastBaselineVersion, upstreamVersion}) {
		t.Fatalf("history = %v", got)
	}
}

func TestUpgradeFromForkDoesNotBaselineUnrelatedMigrations(t *testing.T) {
	db := open(t)
	loadForkFixture(t, db)
	files := withLater(t)
	files["20261222000000_intermediate.yml"] = &fstest.MapFile{Data: []byte(
		"operations:\n  - addColumn: { table: proxy_host, column: { name: intermediate_col, type: integer } }\n")}
	if err := up(db, "sqlite", files); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("SELECT intermediate_col FROM proxy_host"); err != nil {
		t.Fatalf("intermediate migration did not run: %v", err)
	}
	if _, err := db.Exec("SELECT later_col FROM proxy_host"); err != nil {
		t.Fatalf("later migration did not run: %v", err)
	}
}

func TestUpgradeFromForkRefusesMissingGoMigration(t *testing.T) {
	db := open(t)
	loadForkFixture(t, db)
	files := withLater(t)
	delete(files, "20261230000000_upstream_services.yml")
	if err := up(db, "sqlite", files); err == nil || !strings.Contains(err.Error(), "missing Go migration") {
		t.Fatalf("err = %v", err)
	}
	if got := history(t, db); len(got) != 0 {
		t.Fatalf("history = %v", got)
	}
}

func TestUpgradeFromForkRefusesIncompleteSchema(t *testing.T) {
	for _, test := range []struct {
		name    string
		queries []string
		want    string
	}{
		{"missing table", nil, "upstream services table is incomplete"},
		{"missing column", []string{upstreamDDL}, "index is missing"},
		{"missing index", []string{upstreamDDL, upstreamLinkDDL}, "index is missing"},
		{"missing foreign key", []string{upstreamDDL, "ALTER TABLE proxy_host ADD COLUMN upstream_service_id varchar(36)", upstreamIndexDDL}, "foreign key is missing"},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := open(t)
			loadFixture(t, db, "knex_complete.sql")
			for _, query := range test.queries {
				execSQL(t, db, query)
			}
			recordUpstreamMigration(t, db)
			for range 2 {
				if err := Up(); err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("err = %v, want %q", err, test.want)
				}
				if got := history(t, db); len(got) != 0 {
					t.Fatalf("incomplete schema marked as applied: %v", got)
				}
			}
		})
	}
}

func TestUpgradeFromForkStillRefusesUnknownMigrations(t *testing.T) {
	db := open(t)
	loadForkFixture(t, db)
	execSQL(t, db, "INSERT INTO migrations (name, batch) VALUES ('20270101000000_unknown.js', 2)")
	if err := Up(); err == nil || !strings.Contains(err.Error(), "20270101000000_unknown") {
		t.Fatalf("err = %v", err)
	}
	if got := history(t, db); len(got) != 0 {
		t.Fatalf("unknown schema marked as applied: %v", got)
	}
}

func TestUpgradeFromForkRefusesOrphanedUpstreamReferences(t *testing.T) {
	db := open(t)
	loadForkFixture(t, db)
	// Legacy SQLite can have foreign key enforcement disabled; model such a
	// database without changing the existing application's connection policy.
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(context.Background(), "PRAGMA foreign_keys = OFF"); err != nil {
		_ = conn.Close()
		t.Fatal(err)
	}
	_, err = conn.ExecContext(context.Background(), `INSERT INTO proxy_host (created_on, modified_on,
		owner_user_id, domain_names, forward_host, forward_port, meta, upstream_service_id)
		VALUES ('2026-12-01', '2026-12-01', 1, '["example.test"]', '127.0.0.1', 80, '{}', ?)`, upstreamID)
	_ = conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := Up(); err == nil || !strings.Contains(err.Error(), "referencing missing upstream services") {
		t.Fatalf("err = %v", err)
	}
	if got := history(t, db); len(got) != 0 {
		t.Fatalf("schema with orphaned references marked as applied: %v", got)
	}
}
