package application

import (
	"fmt"
	"strings"

	"querylight/internal/database"
)

func mysqlPreviewSQL(relation string, columns []TableColumn, keys []string, req TablePreviewRequest) (string, []any, error) {
	known := make(map[string]bool, len(columns))
	for _, column := range columns {
		known[column.Name] = true
	}
	predicates := make([]string, 0, len(req.Filters))
	args := make([]any, 0, len(req.Filters))
	for _, filter := range req.Filters {
		if !known[filter.Column] {
			return "", nil, errPreviewColumn
		}
		name := database.QuoteIdentifier(filter.Column)
		value := "CONVERT(" + name + " USING utf8mb4)"
		switch filter.Op {
		case "contains":
			predicates = append(predicates, "LOCATE(CAST(LOWER(CONVERT(? USING utf8mb4)) AS BINARY), CAST(LOWER("+value+") AS BINARY)) > 0")
			args = append(args, filter.Value)
		case "equals":
			predicates = append(predicates, "CAST("+value+" AS BINARY) = CAST(CONVERT(? USING utf8mb4) AS BINARY)")
			args = append(args, filter.Value)
		case "is_null":
			predicates = append(predicates, name+" IS NULL")
		case "is_not_null":
			predicates = append(predicates, name+" IS NOT NULL")
		}
	}
	statement := "SELECT * FROM " + relation
	if len(predicates) > 0 {
		statement += " WHERE " + strings.Join(predicates, " AND ")
	}
	order := make([]string, 0, len(keys)+2)
	if req.SortColumn != "" {
		if !known[req.SortColumn] {
			return "", nil, errPreviewColumn
		}
		name := database.QuoteIdentifier(req.SortColumn)
		direction := " ASC"
		if req.SortDirection == "desc" {
			direction = " DESC"
		}
		order = append(order, name+" IS NULL", name+direction)
	}
	for _, key := range keys {
		if key != req.SortColumn {
			order = append(order, database.QuoteIdentifier(key))
		}
	}
	if len(order) > 0 {
		statement += " ORDER BY " + strings.Join(order, ", ")
	}
	limit, err := previewLimit(req, len(keys) > 0)
	return statement + limit, args, err
}

func previewLimit(req TablePreviewRequest, keyed bool) (string, error) {
	if !keyed && req.Offset != 0 {
		return "", &applyFailure{failure("validation", "Pagination requires a primary key.")}
	}
	size := MaxRows
	if keyed && req.PageSize != 0 {
		size = req.PageSize
	}
	limit := fmt.Sprintf(" LIMIT %d", size+1)
	if req.Offset != 0 {
		limit += fmt.Sprintf(" OFFSET %d", req.Offset)
	}
	return limit, nil
}

func finishTablePreview(result *QueryResult, metadata *TableMetadata, preview TablePreviewRequest, keyed bool) {
	result.Table = metadata
	result.Notice = "Table preview · first 500 rows."
	if keyed {
		size := preview.PageSize
		if size != 0 && len(result.Rows) > size {
			result.Rows = result.Rows[:size]
			result.Truncated = true
		}
		if result.Truncated && len(result.Rows) > 0 && preview.Offset+len(result.Rows) <= maxPreviewOffset {
			result.NextOffset = preview.Offset + len(result.Rows)
		}
		if len(result.Rows) > 0 {
			result.Notice = fmt.Sprintf("Table preview · rows %d–%d.", preview.Offset+1, preview.Offset+len(result.Rows))
		} else {
			result.Notice = "Table preview · no rows on this page."
		}
		if result.Truncated && result.NextOffset == 0 {
			result.Notice += " Preview limit reached. Use filters to narrow the result."
		}
	}
	if !keyed {
		result.Notice += " No primary key: order may change."
	}
}
