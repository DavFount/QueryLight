package application

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	values "querylight/internal/database"
)

const maxCSVRows = 1000
const maxCSVBytes = 1024 * 1024
const csvSampleRows = 8

type csvSource struct {
	token, name, inspectionID string
	data                      []byte
}

type CSVSourceReply struct {
	Token     string   `json:"token"`
	Name      string   `json:"name"`
	Cancelled bool     `json:"cancelled"`
	Error     *Failure `json:"error"`
}

type CSVColumnMapping struct {
	Source int    `json:"source"`
	Column string `json:"column"`
	Empty  string `json:"empty"`
}

type CSVImportRequest struct {
	Token     string             `json:"token"`
	Delimiter string             `json:"delimiter"`
	Header    bool               `json:"header"`
	Mappings  []CSVColumnMapping `json:"mappings"`
}

type CSVSampleRow struct {
	Line   int      `json:"line"`
	Values []string `json:"values"`
}

type CSVPreviewReply struct {
	Headers  []string       `json:"headers"`
	Sample   []CSVSampleRow `json:"sample"`
	RowCount int            `json:"rowCount"`
	Error    *Failure       `json:"error"`
}

func (s *Service) LoadCSVSource(inspectionID, path string) CSVSourceReply {
	unavailable := CSVSourceReply{Error: failure("csv_file", "Could not read the selected CSV file.")}
	initial, err := os.Stat(path)
	if err != nil || !initial.Mode().IsRegular() {
		return unavailable
	}
	file, err := os.Open(path)
	if err != nil {
		return unavailable
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return unavailable
	}
	data, err := io.ReadAll(io.LimitReader(file, maxCSVBytes+1))
	if err != nil {
		return unavailable
	}
	if len(data) > maxCSVBytes {
		return CSVSourceReply{Error: failure("limit", "Choose a UTF-8 CSV file of up to 1 MiB.")}
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return CSVSourceReply{Error: failure("csv_encoding", "Use a UTF-8 CSV file without NUL characters.")}
	}
	source := &csvSource{token: uuid.NewString(), name: filepath.Base(path), inspectionID: inspectionID, data: data}
	s.mu.Lock()
	defer s.mu.Unlock()
	preview := s.operations[inspectionID]
	if preview == nil || preview.inspection == nil || preview.view.Result == nil || preview.view.Result.Table == nil || !preview.view.Result.Table.InsertCandidate || preview.applyLocked {
		return CSVSourceReply{Error: failure("preview", "Refresh an eligible table before importing.")}
	}
	s.csvImport = source
	return CSVSourceReply{Token: source.token, Name: source.name}
}

func (s *Service) ReleaseCSVSource(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.csvImport != nil && s.csvImport.token == token {
		s.csvImport = nil
	}
}

func parseCSV(source *csvSource, req CSVImportRequest) (CSVPreviewReply, []CSVSampleRow) {
	reader := csv.NewReader(bytes.NewReader(source.data))
	switch req.Delimiter {
	case "comma":
		reader.Comma = ','
	case "semicolon":
		reader.Comma = ';'
	case "tab":
		reader.Comma = '\t'
	default:
		return CSVPreviewReply{Error: failure("csv_delimiter", "Choose comma, semicolon, or tab.")}, nil
	}
	first, err := reader.Read()
	if err != nil {
		return CSVPreviewReply{Error: csvParseFailure(err)}, nil
	}
	if len(first) > MaxColumns {
		return CSVPreviewReply{Error: failure("limit", "CSV files support up to 256 columns.")}, nil
	}
	headers := make([]string, len(first))
	for i, name := range first {
		headers[i] = fmt.Sprintf("Column %d", i+1)
		if req.Header && name != "" {
			headers[i] = csvSampleValue(name)
		}
	}
	rows := make([]CSVSampleRow, 0)
	add := func(fields []string) *Failure {
		line, _ := reader.FieldPos(0)
		if len(rows) >= maxCSVRows {
			return failure("limit", "A CSV import supports up to 1,000 data rows.")
		}
		for i, value := range fields {
			if len(value) > values.MaxCellBytes {
				return failure("limit", fmt.Sprintf("CSV line %d, column %d exceeds 256 KiB.", line, i+1))
			}
		}
		rows = append(rows, CSVSampleRow{Line: line, Values: fields})
		return nil
	}
	if !req.Header {
		if fail := add(first); fail != nil {
			return CSVPreviewReply{Error: fail}, nil
		}
	}
	for {
		fields, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return CSVPreviewReply{Error: csvParseFailure(err)}, nil
		}
		if fail := add(fields); fail != nil {
			return CSVPreviewReply{Error: fail}, nil
		}
	}
	if len(rows) == 0 {
		return CSVPreviewReply{Error: failure("csv_empty", "The CSV has no data rows.")}, nil
	}
	sample := make([]CSVSampleRow, 0, min(len(rows), csvSampleRows))
	for _, row := range rows[:min(len(rows), csvSampleRows)] {
		fields := make([]string, len(row.Values))
		for i, value := range row.Values {
			fields[i] = csvSampleValue(value)
		}
		sample = append(sample, CSVSampleRow{Line: row.Line, Values: fields})
	}
	return CSVPreviewReply{Headers: headers, Sample: sample, RowCount: len(rows)}, rows
}

func csvSampleValue(value string) string {
	if len(value) <= 120 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= 120 {
		return value
	}
	return string(runes[:120]) + "…"
}

func csvParseFailure(err error) *Failure {
	var parse *csv.ParseError
	if errors.As(err, &parse) {
		message := "Malformed CSV. Check quoting and the selected delimiter."
		if errors.Is(parse.Err, csv.ErrFieldCount) {
			message = "The row has a different number of columns."
		}
		return failure("csv_format", fmt.Sprintf("CSV line %d: %s", parse.Line, message))
	}
	return failure("csv_empty", "The CSV has no data rows.")
}

func (s *Service) prepareCSV(req CSVImportRequest) (CSVPreviewReply, ApplyRequest) {
	s.mu.Lock()
	source := s.csvImport
	var metadata *TableMetadata
	if source != nil && source.token == req.Token {
		if op := s.operations[source.inspectionID]; op != nil && !op.applyLocked && op.view.Result != nil {
			metadata = op.view.Result.Table
		}
	}
	s.mu.Unlock()
	if metadata == nil || !metadata.InsertCandidate {
		return CSVPreviewReply{Error: failure("preview", "Choose the CSV again from a fresh table preview.")}, ApplyRequest{}
	}
	preview, rows := parseCSV(source, req)
	if preview.Error != nil || len(req.Mappings) == 0 {
		return preview, ApplyRequest{}
	}
	columns := make(map[string]TableColumn, len(metadata.Columns))
	for _, column := range metadata.Columns {
		columns[column.Name] = column
	}
	seen := make(map[string]bool)
	seenSources := make(map[int]bool)
	for _, mapping := range req.Mappings {
		column, exists := columns[mapping.Column]
		if !exists || !column.Insertable || seen[mapping.Column] || seenSources[mapping.Source] || mapping.Source < 0 || mapping.Source >= len(preview.Headers) {
			preview.Error = failure("csv_mapping", "Map each source column to a different writable table column.")
			return preview, ApplyRequest{}
		}
		if mapping.Empty != "value" && mapping.Empty != "default" && (mapping.Empty != "null" || !column.Nullable) {
			preview.Error = failure("csv_mapping", "Choose an empty-field rule supported by the mapped column.")
			return preview, ApplyRequest{}
		}
		seen[mapping.Column] = true
		seenSources[mapping.Source] = true
	}
	result := ApplyRequest{InspectionID: source.inspectionID, Inserts: make([]InsertDraft, 0, len(rows)), csvLines: make([]int, 0, len(rows))}
	for _, row := range rows {
		insert := InsertDraft{}
		for _, mapping := range req.Mappings {
			text := row.Values[mapping.Source]
			mode := "value"
			if text == "" {
				mode = mapping.Empty
			}
			if mode == "default" {
				continue
			}
			if mode == "value" && csvIntegerColumn(columns[mapping.Column]) && (!numericCheck.MatchString(text) || strings.Contains(text, ".")) {
				preview.Error = failure("csv_value", fmt.Sprintf("CSV line %d, column %d: %s requires a whole number. Check the value or empty-field rule.", row.Line, mapping.Source+1, mapping.Column))
				return preview, ApplyRequest{}
			}
			insert.Values = append(insert.Values, InsertValue{Column: mapping.Column, Mode: mode, Text: text})
		}
		result.Inserts = append(result.Inserts, insert)
		result.csvLines = append(result.csvLines, row.Line)
	}
	if encoded, err := json.Marshal(result); err != nil || len(encoded) > maxDraftBytes {
		preview.Error = failure("limit", "The mapped import exceeds 1 MiB. Import a smaller batch or skip large columns.")
		return preview, ApplyRequest{}
	}
	return preview, result
}

func csvIntegerColumn(column TableColumn) bool {
	switch strings.ToLower(column.DataType) {
	case "tinyint", "smallint", "mediumint", "bigint", "int", "integer", "int2", "int4", "int8":
		return true
	default:
		return false
	}
}

func (s *Service) PreviewCSVImport(req CSVImportRequest) CSVPreviewReply {
	preview, _ := s.prepareCSV(req)
	return preview
}

func (s *Service) StartCSVImport(req CSVImportRequest) ActionReply {
	preview, apply := s.prepareCSV(req)
	if preview.Error != nil {
		return ActionReply{Error: preview.Error}
	}
	if len(apply.Inserts) == 0 {
		return ActionReply{Error: failure("csv_mapping", "Map at least one CSV column to import.")}
	}
	return s.StartApply(apply)
}

func csvApplyError(req ApplyRequest, index int, err error) error {
	if index >= len(req.csvLines) {
		return err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	detail := safeError(err)
	var rejected *applyFailure
	if errors.As(err, &rejected) {
		detail = rejected.failure
	}
	return &applyFailure{failure(detail.Code, fmt.Sprintf("CSV line %d: %s The import was rolled back.", req.csvLines[index], detail.Message))}
}
