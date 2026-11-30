//go:build livetls

package application

import (
	"context"
	"os"
	"strconv"
	"testing"
)

// Separate opt-in tag: never runs fixture mutation suites against this endpoint.
// Connection testing performs only authentication, ping, and version discovery.
func TestLiveTrustedTLSConnection(t *testing.T) {
	var config ConnectionConfig
	if id := os.Getenv("QUERYLIGHT_TLS_PROFILE_ID"); id != "" {
		var fail *Failure
		config, fail = NewProfileStore().savedConfig(id, nil)
		if fail != nil {
			t.Fatalf("could not resolve saved connection (%s)", fail.Code)
		}
		// Use the existing credential reference, but require verification for
		// this ephemeral probe. Never rewrite the saved profile or its secret.
		config.TLS = true
	} else {
		host := os.Getenv("QUERYLIGHT_TLS_HOST")
		if host == "" {
			t.Skip("set QUERYLIGHT_TLS_* locally to opt in; never put a password in test arguments")
		}
		port, err := strconv.Atoi(os.Getenv("QUERYLIGHT_TLS_PORT"))
		if err != nil || port < 1 || port > 65535 {
			t.Fatal("set a valid QUERYLIGHT_TLS_PORT")
		}
		engine := os.Getenv("QUERYLIGHT_TLS_ENGINE")
		if engine != "mysql" && engine != "postgresql" {
			t.Fatal("QUERYLIGHT_TLS_ENGINE must be mysql (including MariaDB) or postgresql")
		}
		config = ConnectionConfig{Engine: engine, Host: host, Port: port,
			User: os.Getenv("QUERYLIGHT_TLS_USER"), Password: os.Getenv("QUERYLIGHT_TLS_PASSWORD"),
			Database: os.Getenv("QUERYLIGHT_TLS_DATABASE"), TLS: true}
	}
	service := NewService(context.Background())
	defer service.Shutdown()
	reply := service.Connect(config, true)
	if reply.Error != nil {
		t.Fatalf("verified TLS Test Connection failed (%s); inspect connection settings privately", reply.Error.Code)
	}
	if reply.Connection == nil || !reply.Connection.TLS || reply.Connection.ID != "" || service.HasOpenWork() {
		t.Fatal("test-only connection must verify TLS and retain no connection/session")
	}
}
