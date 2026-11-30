//go:build nativeacceptance && (windows || darwin)

package credentials

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

// Explicit opt-in: touches only a new, synthetic Querylight test vault item.
func TestNativeVaultRoundTrip(t *testing.T) {
	id := "acceptance-" + uuid.NewString()
	vault := SystemVault{}
	t.Cleanup(func() {
		if err := vault.Delete(id); err != nil && !errors.Is(err, ErrMissing) {
			t.Error("synthetic vault item cleanup failed")
		}
	})
	if _, err := vault.Get(id); !errors.Is(err, ErrMissing) {
		t.Fatal("new test item must be missing")
	}
	if err := vault.Set(id, "querylight-synthetic-acceptance-only"); err != nil {
		t.Fatal("could not store synthetic credential")
	}
	value, err := (SystemVault{}).Get(id)
	if err != nil || value != "querylight-synthetic-acceptance-only" {
		t.Fatal("fresh vault adapter could not read synthetic credential")
	}
	if err := vault.Set(id, "querylight-synthetic-replacement"); err != nil {
		t.Fatal("could not replace synthetic credential")
	}
	value, err = (SystemVault{}).Get(id)
	if err != nil || value != "querylight-synthetic-replacement" {
		t.Fatal("replacement was not retained")
	}
	if err := vault.Delete(id); err != nil {
		t.Fatal("could not remove synthetic credential")
	}
	if _, err := vault.Get(id); !errors.Is(err, ErrMissing) {
		t.Fatal("deleted credential remained readable")
	}
}
