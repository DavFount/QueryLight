package application

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDesktopHistoryScopeAndOptOut(t *testing.T) {
	s := NewService(t.Context())
	s.history = &historyStore{path: filepath.Join(t.TempDir(), "query-history.json")}
	cfg := ConnectionConfig{Host: "localhost", Port: 13307, User: "fixture", TLS: false}
	key := connectionHistoryKey(cfg)
	cfg.User = "another"
	other := connectionHistoryKey(cfg)
	s.connections["first"] = &connection{historyKey: key}
	s.connections["second"] = &connection{historyKey: other}

	if history := s.ListHistory("first"); history.Error != nil || !history.Enabled || !history.Notice {
		t.Fatal("first use should show the default-on history disclosure")
	}
	query := ExecutionRequest{Mode: "rows", SQL: "SELECT 'test';"}
	if fail := s.history.record(key, "querylight_test", query); fail != nil {
		t.Fatal(fail)
	}
	history := s.ListHistory("first")
	if history.Error != nil || history.Notice || len(history.Entries) != 1 ||
		history.Entries[0].SQL != query.SQL || history.Entries[0].Schema != "querylight_test" {
		t.Fatal("submitted query was not saved in its editor context")
	}
	if history := s.ListHistory("second"); len(history.Entries) != 0 {
		t.Fatal("another account could see the first connection’s entries")
	}
	if reply := s.SetHistoryEnabled("first", false); reply.Error != nil || reply.Enabled {
		t.Fatal("could not turn off history")
	}
	if fail := s.history.record(key, "querylight_test", query); fail != nil {
		t.Fatal(fail)
	}
	s.history = &historyStore{path: s.history.path}
	if history := s.ListHistory("first"); history.Error != nil || history.Enabled || len(history.Entries) != 1 {
		t.Fatal("history setting did not persist or an opted-out run was recorded")
	}
	if fail := s.history.record(other, "", query); fail != nil {
		t.Fatal(fail)
	}
	if reply := s.ClearHistory("first"); reply.Error != nil || len(reply.Entries) != 0 ||
		len(s.ListHistory("second").Entries) != 1 {
		t.Fatal("clear did not stay scoped to the requested connection")
	}
}

func TestHistoryRetentionAndBounds(t *testing.T) {
	now := time.Now()
	f := historyFile{Records: []historyRecord{{Entry: HistoryEntry{RecordedAt: now.Add(-31 * 24 * time.Hour).Format(time.RFC3339Nano)}}}}
	for i := 0; i < maxHistoryEntries+1; i++ {
		f.Records = append(f.Records, historyRecord{Entry: HistoryEntry{RecordedAt: now.Format(time.RFC3339Nano), SQL: "SELECT 1"}})
	}
	if !f.prune(now) || len(f.Records) != maxHistoryEntries {
		t.Fatal("history did not expire old entries and enforce the entry count")
	}
	for i := range f.Records {
		f.Records[i].Entry.SQL = strings.Repeat("x", MaxSQLBytes)
	}
	if !f.prune(now) || len(f.Records) != maxHistoryBytes/MaxSQLBytes {
		t.Fatal("history did not enforce the total text size")
	}
}
