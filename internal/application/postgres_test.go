package application

import (
	"testing"
)

func TestPostgreSQLConnectionSecurity(t *testing.T) {
	cfg := ConnectionConfig{Engine: enginePostgres, Host: "db.example.test", Port: 5432, User: "fixture", Database: "ops", TLS: true}
	verified, err := postgresConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if verified.TLSConfig == nil || verified.TLSConfig.ServerName != cfg.Host ||
		verified.TLSConfig.InsecureSkipVerify || len(verified.Fallbacks) != 0 {
		t.Fatal("verified TLS must validate the server and provide no plaintext fallback")
	}
	cfg.TLS = false
	local, err := postgresConfig(cfg)
	if err != nil || local.TLSConfig != nil || len(local.Fallbacks) != 0 {
		t.Fatal("explicit local plaintext should use a single configured destination")
	}
}

func TestPostgreSQLProfileContext(t *testing.T) {
	legacy := ConnectionProfile{Host: "db.example.test", Port: 3306, User: "fixture", TLS: true}
	mysql := legacy
	mysql.Engine = engineMySQL
	if passwordAccount("fixture", legacy) != passwordAccount("fixture", mysql) {
		t.Fatal("engine selection must preserve existing MariaDB/MySQL credential references")
	}
	pg := legacy
	pg.Engine, pg.Database = enginePostgres, "ops"
	other := pg
	other.Database = "test"
	if passwordAccount("fixture", pg) == passwordAccount("fixture", other) ||
		passwordAccount("fixture", pg) == passwordAccount("fixture", legacy) {
		t.Fatal("PostgreSQL password references must include the engine and database")
	}
	cfg := ConnectionConfig{Engine: enginePostgres, Host: pg.Host, Port: pg.Port, User: pg.User, TLS: pg.TLS, Database: pg.Database}
	key := connectionHistoryKey(cfg)
	cfg.Database = other.Database
	if key == connectionHistoryKey(cfg) {
		t.Fatal("PostgreSQL history must be scoped to the connected database")
	}
}
