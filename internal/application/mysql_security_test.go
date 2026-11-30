package application

import "testing"

func TestMySQLVerifiedTLSHasNoDowngrade(t *testing.T) {
	for _, verified := range []bool{true, false} {
		config := mysqlConfig(ConnectionConfig{Host: "db.example.test", Port: 3306, User: "fixture", Password: "synthetic-only", TLS: verified})
		if verified && config.TLSConfig != "true" {
			t.Fatal("verified TLS must use driver certificate verification")
		}
		if !verified && config.TLSConfig != "" {
			t.Fatal("plaintext fixture setting changed")
		}
		if config.AllowFallbackToPlaintext || config.MultiStatements || config.ParseTime {
			t.Fatal("security/lossless defaults changed")
		}
		if config.Addr != "db.example.test:3306" || config.Timeout <= 0 || config.ReadTimeout <= 0 || config.WriteTimeout <= 0 {
			t.Fatal("host binding and transport timeouts must remain configured")
		}
	}
}
