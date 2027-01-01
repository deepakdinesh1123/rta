package query

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidSQL is returned when a custom SQL query is syntactically invalid,
// contains multiple statements, is not a read-only SELECT, or references
// disallowed tables or functions.
var ErrInvalidSQL = errors.New("invalid or disallowed SQL query")

// SQLSerializer parses a SQL string into DuckDB's JSON AST via json_serialize_sql.
type SQLSerializer func(ctx context.Context, sql string) (string, error)

type serializedSQLResponse struct {
	Error        bool              `json:"error"`
	ErrorType    string            `json:"error_type"`
	ErrorMessage string            `json:"error_message"`
	Statements   []json.RawMessage `json:"statements"`
}

// allowedBaseTables restricts BASE_TABLE references to the DuckLake telemetry tables.
var allowedBaseTables = map[string]struct{}{
	"traces":  {},
	"metrics": {},
	"logs":    {},
}

// allowedTableFunctions restricts TABLE_FUNCTION calls in FROM clauses to safe pure generators.
var allowedTableFunctions = map[string]struct{}{
	"unnest":          {},
	"range":           {},
	"generate_series": {},
	"repeat":          {},
}

// blockedScalarFunctions blocks introspection and environment-leaking scalar functions.
var blockedScalarFunctions = map[string]struct{}{
	"current_setting":      {},
	"getenv":               {},
	"getvariable":          {},
	"duckdb_secrets":       {},
	"duckdb_settings":      {},
	"duckdb_tables":        {},
	"duckdb_databases":     {},
	"duckdb_extensions":    {},
	"duckdb_functions":     {},
	"duckdb_variables":     {},
	"current_database":     {},
	"current_catalog":      {},
	"current_schema":       {},
	"current_schemas":      {},
	"version":              {},
	"pragma_version":       {},
	"pragma_database_list": {},
	"json_serialize_sql":   {},
	"txid_current":         {},
}

// allowedRootQueryNodeTypes restricts the top-level statement AST node to read-only SELECT forms.
var allowedRootQueryNodeTypes = map[string]struct{}{
	"SELECT_NODE":        {},
	"SET_OPERATION_NODE": {},
	"CTE_NODE":           {},
	"RECURSIVE_CTE_NODE": {},
	"PIVOT_NODE":         {},
}

// ValidateCustomSQL validates that rawSQL is a single read-only SELECT statement
// referencing only allowed DuckLake telemetry tables (or CTEs defined within the query)
// and safe functions.
func ValidateCustomSQL(ctx context.Context, serialize SQLSerializer, rawSQL string) error {
	_, err := ValidateAndExtractSignals(ctx, serialize, rawSQL)
	return err
}

// ValidateAndExtractSignals validates rawSQL and returns the deduplicated list of referenced
// DuckLake telemetry signals ("traces", "metrics", "logs").
func ValidateAndExtractSignals(ctx context.Context, serialize SQLSerializer, rawSQL string) ([]string, error) {
	trimmed := strings.TrimSpace(rawSQL)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: query cannot be empty", ErrInvalidSQL)
	}

	astJSON, err := serialize(ctx, trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSQL, err)
	}

	var parsed serializedSQLResponse
	if err := json.Unmarshal([]byte(astJSON), &parsed); err != nil {
		return nil, fmt.Errorf("%w: failed to decode SQL AST: %v", ErrInvalidSQL, err)
	}

	if parsed.Error {
		msg := strings.TrimSpace(parsed.ErrorMessage)
		if msg == "" {
			msg = "only single read-only SELECT statements are allowed"
		}
		return nil, fmt.Errorf("%w: %s", ErrInvalidSQL, msg)
	}

	if len(parsed.Statements) != 1 {
		return nil, fmt.Errorf("%w: exactly one SELECT statement is required", ErrInvalidSQL)
	}

	var stmt map[string]any
	if err := json.Unmarshal(parsed.Statements[0], &stmt); err != nil {
		return nil, fmt.Errorf("%w: failed to decode statement AST: %v", ErrInvalidSQL, err)
	}

	// Explicitly verify the top-level statement is a read-only SELECT query node.
	rootNode, ok := stmt["node"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: only read-only SELECT statements are allowed", ErrInvalidSQL)
	}
	rootType, _ := rootNode["type"].(string)
	if _, allowed := allowedRootQueryNodeTypes[rootType]; !allowed {
		return nil, fmt.Errorf("%w: statement type %q is not permitted", ErrInvalidSQL, rootType)
	}

	signalsSet := make(map[string]struct{}, 3)
	if err := validateASTNode(stmt, nil, signalsSet); err != nil {
		return nil, err
	}

	signals := make([]string, 0, len(signalsSet))
	for _, sig := range []string{"traces", "metrics", "logs"} {
		if _, ok := signalsSet[sig]; ok {
			signals = append(signals, sig)
		}
	}
	return signals, nil
}

func withLocalCTEs(node map[string]any, parentCTEs map[string]struct{}) map[string]struct{} {
	cteMapRaw, ok := node["cte_map"]
	if !ok {
		return parentCTEs
	}
	cteMap, ok := cteMapRaw.(map[string]any)
	if !ok {
		return parentCTEs
	}
	entries, ok := cteMap["map"].([]any)
	if !ok || len(entries) == 0 {
		return parentCTEs
	}

	scoped := make(map[string]struct{}, len(parentCTEs)+len(entries))
	for k := range parentCTEs {
		scoped[k] = struct{}{}
	}
	for _, entry := range entries {
		if m, ok := entry.(map[string]any); ok {
			if key, ok := m["key"].(string); ok && key != "" {
				scoped[strings.ToLower(key)] = struct{}{}
			}
		}
	}
	return scoped
}

func validateASTNode(node any, cteNames map[string]struct{}, signals map[string]struct{}) error {
	switch v := node.(type) {
	case map[string]any:
		scopedCTEs := withLocalCTEs(v, cteNames)
		nodeType, _ := v["type"].(string)

		switch nodeType {
		case "TABLE_FUNCTION":
			fnName := extractFunctionName(v["function"])
			if _, ok := allowedTableFunctions[fnName]; !ok {
				return fmt.Errorf("%w: table function %q is not permitted", ErrInvalidSQL, fnName)
			}

		case "BASE_TABLE":
			if err := validateBaseTable(v, scopedCTEs, signals); err != nil {
				return err
			}

		case "FUNCTION":
			if class, _ := v["class"].(string); class == "FUNCTION" {
				fnName := strings.ToLower(strings.TrimSpace(stringField(v, "function_name")))
				if _, blocked := blockedScalarFunctions[fnName]; blocked {
					return fmt.Errorf("%w: function %q is not permitted", ErrInvalidSQL, fnName)
				}
			}
		}

		for _, child := range v {
			if err := validateASTNode(child, scopedCTEs, signals); err != nil {
				return err
			}
		}

	case []any:
		for _, item := range v {
			if err := validateASTNode(item, cteNames, signals); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateBaseTable(node map[string]any, cteNames map[string]struct{}, signals map[string]struct{}) error {
	catalog := strings.ToLower(strings.TrimSpace(stringField(node, "catalog_name")))
	schema := strings.ToLower(strings.TrimSpace(stringField(node, "schema_name")))
	table := strings.ToLower(strings.TrimSpace(stringField(node, "table_name")))

	// Allow CTE references defined in the same query.
	if catalog == "" && schema == "" {
		if _, isCTE := cteNames[table]; isCTE {
			return nil
		}
	}

	// Allow only rta_lake.{traces,metrics,logs} (or rta_lake.main.{traces,metrics,logs}).
	isLakeCatalog := (catalog == "" && schema == "rta_lake") ||
		(catalog == "rta_lake" && (schema == "" || schema == "main"))

	if isLakeCatalog {
		if _, ok := allowedBaseTables[table]; ok {
			if signals != nil {
				signals[table] = struct{}{}
			}
			return nil
		}
	}

	return fmt.Errorf("%w: access to table %q is not permitted (allowed: rta_lake.traces, rta_lake.metrics, rta_lake.logs)", ErrInvalidSQL, formatTableRef(catalog, schema, table))
}

// ScopeCustomSQLToTimeRange rewrites bare DuckLake table references
// (rta_lake.{traces,metrics,logs} and rta_lake.main.{traces,metrics,logs}) outside
// SQL literals and comments into time-bounded subqueries so req.TimeRange is always
// enforced on custom SQL queries.
func ScopeCustomSQLToTimeRange(rawSQL string, startNano, endNano int64) string {
	signalTSCol := map[string]string{
		"traces":  "start_time_unix_nano",
		"metrics": "time_unix_nano",
		"logs":    "timestamp_unix_nano",
	}

	var out strings.Builder
	out.Grow(len(rawSQL) + 128)
	n := len(rawSQL)
	i := 0

	isIdentChar := func(b byte) bool {
		return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
	}

	for i < n {
		c := rawSQL[i]

		// Skip single-quoted string literals ('' escapes)
		if c == '\'' {
			start := i
			i++
			for i < n {
				if rawSQL[i] == '\'' {
					i++
					if i < n && rawSQL[i] == '\'' {
						i++
						continue
					}
					break
				}
				i++
			}
			out.WriteString(rawSQL[start:i])
			continue
		}

		// Skip double-quoted identifiers ("" escapes)
		if c == '"' {
			start := i
			i++
			for i < n {
				if rawSQL[i] == '"' {
					i++
					if i < n && rawSQL[i] == '"' {
						i++
						continue
					}
					break
				}
				i++
			}
			out.WriteString(rawSQL[start:i])
			continue
		}

		// Skip -- line comments
		if c == '-' && i+1 < n && rawSQL[i+1] == '-' {
			start := i
			i += 2
			for i < n && rawSQL[i] != '\n' {
				i++
			}
			out.WriteString(rawSQL[start:i])
			continue
		}

		// Skip /* block comments */
		if c == '/' && i+1 < n && rawSQL[i+1] == '*' {
			start := i
			i += 2
			for i+1 < n && (rawSQL[i] != '*' || rawSQL[i+1] != '/') {
				i++
			}
			if i+1 < n {
				i += 2
			} else {
				i = n
			}
			out.WriteString(rawSQL[start:i])
			continue
		}

		// Check for rta_lake.(main.)?(traces|metrics|logs) at an identifier boundary
		if (i == 0 || !isIdentChar(rawSQL[i-1])) && i+9 <= n && strings.EqualFold(rawSQL[i:i+9], "rta_lake.") {
			j := i + 9
			if j+5 <= n && strings.EqualFold(rawSQL[j:j+5], "main.") {
				j += 5
			}
			identStart := j
			for j < n && isIdentChar(rawSQL[j]) {
				j++
			}
			sig := strings.ToLower(rawSQL[identStart:j])
			// Only rewrite table references (not column qualifications like rta_lake.traces.trace_id)
			if tsCol, ok := signalTSCol[sig]; ok && (j >= n || rawSQL[j] != '.') {
				fmt.Fprintf(&out, "(SELECT * FROM rta_lake.%s WHERE %s >= %d AND %s <= %d)", sig, tsCol, startNano, tsCol, endNano)
				i = j
				continue
			}
		}

		out.WriteByte(c)
		i++
	}

	return out.String()
}

func extractFunctionName(raw any) string {
	m, ok := raw.(map[string]any)
	if !ok {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(stringField(m, "function_name")))
}

func stringField(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func formatTableRef(catalog, schema, table string) string {
	var parts []string
	if catalog != "" {
		parts = append(parts, catalog)
	}
	if schema != "" {
		parts = append(parts, schema)
	}
	if table != "" {
		parts = append(parts, table)
	}
	return strings.Join(parts, ".")
}
