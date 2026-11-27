//go:build integration && ((darwin && cgo) || windows)

package credentials

import (
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
)

func TestSystemVault(t *testing.T) {
	if os.Getenv("QUERYLIGHT_TEST_SYSTEM_VAULT") != "1" {
		t.Skip("set QUERYLIGHT_TEST_SYSTEM_VAULT=1 to exercise the real system vault with a disposable entry")
	}
	vault := SystemVault{}
	id := "integration-" + uuid.NewString()
	t.Cleanup(func() {
		if err := vault.Delete(id); err != nil && !errors.Is(err, ErrMissing) {
			t.Error(err)
		}
	})
	for _, password := range []string{"synthetic test credential", "synthetic test replacement 雪"} {
		if err := vault.Set(id, password); err != nil {
			t.Fatal(err)
		}
		if got, err := vault.Get(id); err != nil || got != password {
			t.Fatalf("vault round trip failed: %v", err)
		}
	}
	if err := vault.Delete(id); err != nil {
		t.Fatal(err)
	}
	if _, err := vault.Get(id); !errors.Is(err, ErrMissing) {
		t.Fatalf("expected missing credential after deletion: %v", err)
	}
}
