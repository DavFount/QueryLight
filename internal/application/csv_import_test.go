package application

import (
	"strings"
	"testing"
)

func TestCSVPreviewPreservesQuotedFieldsAndReportsLines(t *testing.T) {
	source := &csvSource{data: []byte("label;note\r\n\"x;y\";\"first\r\nsecond\"\r\nvalue;\r\n")}
	preview, rows := parseCSV(source, CSVImportRequest{Delimiter: "semicolon", Header: true})
	if preview.Error != nil || preview.RowCount != 2 || preview.Headers[1] != "note" {
		t.Fatalf("preview: %+v", preview)
	}
	if rows[0].Values[0] != "x;y" || rows[0].Values[1] != "first\nsecond" || rows[1].Line != 4 || rows[1].Values[1] != "" {
		t.Fatalf("unexpected parsed records: %+v", rows)
	}
	source.data = []byte("id,label\n1,ok\n2\n")
	preview, _ = parseCSV(source, CSVImportRequest{Delimiter: "comma", Header: true})
	if preview.Error == nil || !strings.Contains(preview.Error.Message, "line 3") {
		t.Fatalf("expected row-width error with line number: %+v", preview.Error)
	}
	source.data = []byte(strings.Repeat("x\n", maxCSVRows+1))
	preview, _ = parseCSV(source, CSVImportRequest{Delimiter: "comma"})
	if preview.Error == nil || preview.Error.Code != "limit" {
		t.Fatalf("expected row limit: %+v", preview.Error)
	}
}
