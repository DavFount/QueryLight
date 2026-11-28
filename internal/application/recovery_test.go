package application

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestSQLRecoveryLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sql-recovery.json")
	store := &RecoveryStore{path: path}
	draft := SQLDraft{ID: uuid.NewString(), Address: "127.0.0.1:13306", Schema: "querylight_test", Mode: "statement", SQL: "UPDATE example SET label='draft';"}
	if got := store.List(); got.Error != nil || got.Epoch != "" || len(got.Drafts) != 0 {
		t.Fatalf("recovery should start disabled: %+v", got)
	}
	if got := store.Checkpoint("", draft); got.Error == nil || !errors.Is(statError(path), os.ErrNotExist) {
		t.Fatal("disabled recovery wrote SQL to disk")
	}
	enabled := store.SetEnabled(true)
	if enabled.Error != nil || enabled.Epoch == "" {
		t.Fatalf("enable recovery failed: %+v", enabled.Error)
	}
	if got := store.Checkpoint(enabled.Epoch, draft); got.Error != nil {
		t.Fatal(got.Error)
	}
	draft.SQL += "\n-- unfinished"
	if got := store.Checkpoint(enabled.Epoch, draft); got.Error != nil {
		t.Fatal(got.Error)
	}
	store = &RecoveryStore{path: path}
	reloaded := store.List()
	if reloaded.Error != nil || len(reloaded.Drafts) != 1 || reloaded.Drafts[0] != draft {
		t.Fatal("latest draft did not survive reopening the store")
	}
	if got := store.Delete(enabled.Epoch, draft.ID); got.Error != nil || len(store.List().Drafts) != 0 {
		t.Fatal("discard did not remove the draft")
	}
	if got := store.Checkpoint(enabled.Epoch, draft); got.Error != nil {
		t.Fatal(got.Error)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), ".sql-recovery.json-interrupted"), []byte("interrupted draft"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := store.SetEnabled(false); got.Error != nil {
		t.Fatal(got.Error)
	}
	if !errors.Is(statError(path), os.ErrNotExist) ||
		!errors.Is(statError(filepath.Join(filepath.Dir(path), ".sql-recovery.json-interrupted")), os.ErrNotExist) {
		t.Fatal("disabling recovery left SQL on disk")
	}
	reenabled := store.SetEnabled(true)
	if reenabled.Error != nil || reenabled.Epoch == enabled.Epoch || len(reenabled.Drafts) != 0 {
		t.Fatal("re-enabling recovery did not start a fresh inventory")
	}
	if stale := store.Checkpoint(enabled.Epoch, draft); stale.Error == nil || len(store.List().Drafts) != 0 {
		t.Fatal("stale checkpoint revived cleared SQL")
	}
}

func TestSQLRecoveryBounds(t *testing.T) {
	store := &RecoveryStore{path: filepath.Join(t.TempDir(), "sql-recovery.json")}
	enabled := store.SetEnabled(true)
	if enabled.Error != nil {
		t.Fatal(enabled.Error)
	}
	draft := SQLDraft{ID: uuid.NewString(), Address: "127.0.0.1:13306", Mode: "rows", SQL: strings.Repeat("a", MaxSQLBytes)}
	for i := 0; i < maxRecoveryBytes/MaxSQLBytes; i++ {
		draft.ID = uuid.NewString()
		if got := store.Checkpoint(enabled.Epoch, draft); got.Error != nil {
			t.Fatal(got.Error)
		}
	}
	draft.ID = uuid.NewString()
	if got := store.Checkpoint(enabled.Epoch, draft); got.Error == nil || got.Error.Code != "recovery_limit" {
		t.Fatal("accepted a draft beyond the total byte budget")
	}
	draft.SQL += "a"
	if got := store.Checkpoint(enabled.Epoch, draft); got.Error == nil || got.Error.Code != "recovery_limit" {
		t.Fatal("accepted an oversized draft")
	}
}

func statError(path string) error {
	_, err := os.Stat(path)
	return err
}
