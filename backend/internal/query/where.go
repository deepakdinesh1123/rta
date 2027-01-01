package query

import (
	"fmt"
	"strings"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
)

// whereBuilder accumulates parameterized AND-joined WHERE clauses.
// Every builder method is a no-op when its input is nil or empty.
type whereBuilder struct {
	clauses []string
	args    []any
}

func newWhere() *whereBuilder {
	return &whereBuilder{}
}

func (w *whereBuilder) timeRange(col string, tr api.TimeRange) *whereBuilder {
	w.clauses = append(w.clauses, fmt.Sprintf("%s >= ? AND %s <= ?", col, col))
	w.args = append(w.args, tr.StartTimeUnixNano, tr.EndTimeUnixNano)
	return w
}

func (w *whereBuilder) eq(col string, val *string) *whereBuilder {
	if val == nil || *val == "" {
		return w
	}
	w.clauses = append(w.clauses, col+" = ?")
	w.args = append(w.args, *val)
	return w
}

func (w *whereBuilder) in(col string, vals *[]string, upper bool) *whereBuilder {
	if vals == nil || len(*vals) == 0 {
		return w
	}
	placeholders := make([]string, len(*vals))
	for i, v := range *vals {
		placeholders[i] = "?"
		if upper {
			v = strings.ToUpper(v)
		}
		w.args = append(w.args, v)
	}
	expr := col
	if upper {
		expr = "UPPER(" + col + ")"
	}
	w.clauses = append(w.clauses, fmt.Sprintf("%s IN (%s)", expr, strings.Join(placeholders, ",")))
	return w
}

func escapeLikePattern(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func (w *whereBuilder) ilikeAny(cols []string, q *string) *whereBuilder {
	if q == nil || strings.TrimSpace(*q) == "" {
		return w
	}
	pattern := "%" + escapeLikePattern(strings.TrimSpace(*q)) + "%"
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = c + ` ILIKE ? ESCAPE '\'`
		w.args = append(w.args, pattern)
	}
	w.clauses = append(w.clauses, "("+strings.Join(parts, " OR ")+")")
	return w
}

func (w *whereBuilder) gte(col string, val *int64) *whereBuilder {
	if val == nil || *val <= 0 {
		return w
	}
	w.clauses = append(w.clauses, col+" >= ?")
	w.args = append(w.args, *val)
	return w
}

func (w *whereBuilder) lte(col string, val *int64) *whereBuilder {
	if val == nil || *val <= 0 {
		return w
	}
	w.clauses = append(w.clauses, col+" <= ?")
	w.args = append(w.args, *val)
	return w
}

func (w *whereBuilder) add(clause string, args ...any) *whereBuilder {
	w.clauses = append(w.clauses, clause)
	w.args = append(w.args, args...)
	return w
}

func (w *whereBuilder) build() (string, []any) {
	return strings.Join(w.clauses, " AND "), w.args
}

func clampLimit(requested *int, defaultLimit, maxLimit int) int {
	limit := defaultLimit
	if requested != nil && *requested > 0 {
		limit = *requested
		if limit > maxLimit {
			limit = maxLimit
		}
	}
	return limit
}
