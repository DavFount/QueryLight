package application

import "testing"

func TestVersionedColumnChoices(t *testing.T) {
	for _, tc := range []struct {
		version             string
		uuid, inet4, vector bool
	}{
		{"8.4.11", false, false, false},
		{"9.0.0", false, false, true},
		{"10.6.5-MariaDB", false, false, false},
		{"5.5.5-10.7.8-MariaDB", true, false, false},
		{"11.4.12-MariaDB-ubu2404", true, true, false},
		{"11.7.2-MariaDB", true, true, true},
	} {
		types := map[string]ColumnTypeChoice{}
		for _, choice := range mysqlColumnTypes(tc.version) {
			types[choice.Value] = choice
		}
		if (types["uuid"].Value != "") != tc.uuid || (types["inet4"].Value != "") != tc.inet4 || (types["vector"].Value != "") != tc.vector {
			t.Fatalf("unexpected version-specific types for %s", tc.version)
		}
		if types["bigint"].Value == "" || types["decimal"].Argument != "precision" || types["enum"].Argument != "members" {
			t.Fatalf("missing common types for %s", tc.version)
		}
	}
}
