package application

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const maxPreviewOffset = 100_000
const maxPreviewFilters = 8
const maxPreviewFilterBytes = 4096

var errPreviewColumn = errors.New("unknown preview column")
var errPreviewSortType = errors.New("unsupported preview sort type")

type PostgresPreviewFilter struct {
	Column string `json:"column"`
	Op     string `json:"op"`
	Value  string `json:"value"`
}

type PostgresPreviewRequest struct {
	Offset        int                     `json:"offset,omitempty"`
	PageSize      int                     `json:"pageSize,omitempty"`
	ConnectionID  string                  `json:"connectionID"`
	Schema        string                  `json:"schema"`
	Table         string                  `json:"table"`
	Filters       []PostgresPreviewFilter `json:"filters"`
	SortColumn    string                  `json:"sortColumn"`
	SortDirection string                  `json:"sortDirection"`
}

func (r PostgresPreviewRequest) hasOptions() bool {
	return r.Offset != 0 || r.PageSize != 0 || len(r.Filters) != 0 || r.SortColumn != "" || r.SortDirection != ""
}

func (r PostgresPreviewRequest) validate() *Failure {
	if r.Offset < 0 || r.Offset > maxPreviewOffset || !validPageSize(r.PageSize) {
		return failure("validation", "Choose a valid preview page within the first 100,000 rows.")
	}
	if len(r.Filters) > maxPreviewFilters {
		return failure("limit", "A table preview supports up to eight filters.")
	}
	switch {
	case r.SortColumn == "" && r.SortDirection == "":
	case r.SortColumn != "" && validPreviewColumn(r.SortColumn) &&
		(r.SortDirection == "asc" || r.SortDirection == "desc"):
	default:
		return failure("validation", "Choose a column and sort direction.")
	}
	for _, filter := range r.Filters {
		if !validPreviewColumn(filter.Column) || filter.Column == "" || len(filter.Value) > maxPreviewFilterBytes ||
			!utf8.ValidString(filter.Value) || strings.ContainsRune(filter.Value, 0) {
			return failure("validation", "Choose a column and enter a valid filter value up to 4 KiB.")
		}
		switch filter.Op {
		case "equals":
		case "contains":
			if filter.Value == "" {
				return failure("validation", "Enter text for a contains filter.")
			}
		case "is_null", "is_not_null":
			if filter.Value != "" {
				return failure("validation", "NULL filters do not take a value.")
			}
		default:
			return failure("validation", "Choose a supported filter.")
		}
	}
	return nil
}

func validPreviewColumn(value string) bool {
	return len(value) <= 256 && utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

// Names are catalog-validated and quoted, operators are fixed, and user values
// are passed as text parameters. PostgreSQL sorts by the actual column type.
func postgresPreviewSQL(relation string, columns map[string]bool, keys []string, req PostgresPreviewRequest) (string, [][]byte, error) {
	statement := "SELECT * FROM " + relation
	predicates := make([]string, 0, len(req.Filters))
	args := make([][]byte, 0, len(req.Filters))
	for _, filter := range req.Filters {
		if !columns[filter.Column] {
			return "", nil, errPreviewColumn
		}
		column := pgx.Identifier{filter.Column}.Sanitize()
		param := fmt.Sprintf("$%d::pg_catalog.text", len(args)+1)
		switch filter.Op {
		case "contains":
			predicates = append(predicates, "pg_catalog.strpos(pg_catalog.lower("+column+"::pg_catalog.text), pg_catalog.lower("+param+")) > 0")
			args = append(args, []byte(filter.Value))
		case "equals":
			predicates = append(predicates, column+"::pg_catalog.text COLLATE pg_catalog.\"C\" = "+param)
			args = append(args, []byte(filter.Value))
		case "is_null":
			predicates = append(predicates, column+" IS NOT DISTINCT FROM NULL")
		case "is_not_null":
			predicates = append(predicates, column+" IS DISTINCT FROM NULL")
		}
	}
	if len(predicates) > 0 {
		statement += " WHERE " + strings.Join(predicates, " AND ")
	}
	order := make([]string, 0, len(keys)+1)
	if req.SortColumn != "" {
		if !columns[req.SortColumn] {
			return "", nil, errPreviewColumn
		}
		direction := " ASC"
		if req.SortDirection == "desc" {
			direction = " DESC"
		}
		order = append(order, pgx.Identifier{req.SortColumn}.Sanitize()+direction+" NULLS LAST")
	}
	for _, key := range keys {
		if key != req.SortColumn {
			order = append(order, pgx.Identifier{key}.Sanitize())
		}
	}
	if len(order) > 0 {
		statement += " ORDER BY " + strings.Join(order, ", ")
	}
	if len(keys) == 0 && req.Offset != 0 {
		return "", nil, &applyFailure{failure("validation", "Pagination requires a primary key.")}
	}
	size := MaxRows
	if req.PageSize != 0 && len(keys) > 0 {
		size = req.PageSize
	}
	statement += fmt.Sprintf(" LIMIT %d", size+1)
	if req.Offset != 0 {
		statement += fmt.Sprintf(" OFFSET %d", req.Offset)
	}
	return statement, args, nil
}
