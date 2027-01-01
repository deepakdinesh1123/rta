package query

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/ipc"
	"github.com/apache/arrow-go/v18/arrow/memory"
	duckdb "github.com/duckdb/duckdb-go/v2"
)

// ErrResultTooLarge is returned when serialized query output exceeds the configured byte limit.
var ErrResultTooLarge = errors.New("query result size exceeded limit")

// Serializer converts database/sql Rows to Arrow IPC streams or JSON.
type Serializer struct {
	pool           memory.Allocator
	maxResultBytes int64
}

// NewSerializer creates a new Serializer.
func NewSerializer(maxResultBytes int64) *Serializer {
	if maxResultBytes <= 0 {
		maxResultBytes = 50 * 1024 * 1024 // 50MB default
	}
	return &Serializer{
		pool:           memory.NewGoAllocator(),
		maxResultBytes: maxResultBytes,
	}
}

// RowsToArrowIPC converts sql.Rows into an Arrow IPC stream byte slice.
func (s *Serializer) RowsToArrowIPC(rows *sql.Rows) ([]byte, int64, error) {
	colTypes, err := rows.ColumnTypes()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get column types: %w", err)
	}

	numCols := len(colTypes)
	fields := make([]arrow.Field, numCols)
	builders := make([]array.Builder, numCols)

	for i, ct := range colTypes {
		name := ct.Name()
		dbType := strings.ToUpper(ct.DatabaseTypeName())

		var dt arrow.DataType
		var b array.Builder

		switch {
		case strings.Contains(dbType, "INT8") || strings.Contains(dbType, "BIGINT") || strings.Contains(dbType, "UBIGINT") || strings.Contains(dbType, "UINTEGER") || strings.Contains(dbType, "TIME"):
			dt = arrow.PrimitiveTypes.Int64
			b = array.NewInt64Builder(s.pool)
		case strings.Contains(dbType, "INT4") || strings.Contains(dbType, "INT2") || strings.Contains(dbType, "INTEGER") || strings.Contains(dbType, "SMALLINT"):
			dt = arrow.PrimitiveTypes.Int32
			b = array.NewInt32Builder(s.pool)
		case strings.Contains(dbType, "FLOAT") || strings.Contains(dbType, "DOUBLE") || strings.Contains(dbType, "REAL") || strings.Contains(dbType, "DECIMAL"):
			dt = arrow.PrimitiveTypes.Float64
			b = array.NewFloat64Builder(s.pool)
		case strings.Contains(dbType, "BOOL"):
			dt = arrow.FixedWidthTypes.Boolean
			b = array.NewBooleanBuilder(s.pool)
		default:
			// Strings, JSON, UUID, etc.
			dt = arrow.BinaryTypes.String
			b = array.NewStringBuilder(s.pool)
		}

		fields[i] = arrow.Field{Name: name, Type: dt, Nullable: true}
		builders[i] = b
	}

	defer func() {
		for _, b := range builders {
			b.Release()
		}
	}()

	var rowCount int64
	var estimatedSize int64

	vals := make([]any, numCols)
	ptrs := make([]any, numCols)
	for i := range vals {
		ptrs[i] = &vals[i]
	}

	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return nil, 0, fmt.Errorf("failed to scan row: %w", err)
		}

		rowCount++
		for i, val := range vals {
			b := builders[i]
			if val == nil {
				b.AppendNull()
				continue
			}

			switch builder := b.(type) {
			case *array.Int64Builder:
				switch v := val.(type) {
				case int64:
					builder.Append(v)
				case int:
					builder.Append(int64(v))
				case int32:
					builder.Append(int64(v))
				case uint64:
					builder.Append(int64(v))
				case uint32:
					builder.Append(int64(v))
				case uint16:
					builder.Append(int64(v))
				case uint8:
					builder.Append(int64(v))
				case time.Time:
					builder.Append(v.UnixNano())
				default:
					builder.Append(0)
				}
				estimatedSize += 8
			case *array.Int32Builder:
				switch v := val.(type) {
				case int32:
					builder.Append(v)
				case int16:
					builder.Append(int32(v))
				case int8:
					builder.Append(int32(v))
				case int:
					builder.Append(int32(v))
				case int64:
					builder.Append(int32(v))
				default:
					builder.Append(0)
				}
				estimatedSize += 4
			case *array.Float64Builder:
				switch v := val.(type) {
				case float64:
					builder.Append(v)
				case float32:
					builder.Append(float64(v))
				case duckdb.Decimal:
					builder.Append(v.Float64())
				case int64:
					builder.Append(float64(v))
				case int:
					builder.Append(float64(v))
				default:
					builder.Append(0.0)
				}
				estimatedSize += 8
			case *array.BooleanBuilder:
				if v, ok := val.(bool); ok {
					builder.Append(v)
				} else {
					builder.Append(false)
				}
				estimatedSize += 1
			case *array.StringBuilder:
				var str string
				switch v := val.(type) {
				case string:
					str = v
				case []byte:
					str = string(v)
				default:
					str = fmt.Sprintf("%v", v)
				}
				builder.Append(str)
				estimatedSize += int64(len(str))
			}
		}

		if estimatedSize > s.maxResultBytes {
			return nil, 0, fmt.Errorf("%w: exceeded %d bytes", ErrResultTooLarge, s.maxResultBytes)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("error reading rows: %w", err)
	}

	schema := arrow.NewSchema(fields, nil)
	arrays := make([]arrow.Array, numCols)
	for i, b := range builders {
		arrays[i] = b.NewArray()
	}
	defer func() {
		for _, a := range arrays {
			a.Release()
		}
	}()

	record := array.NewRecordBatch(schema, arrays, rowCount)
	defer record.Release()

	var buf bytes.Buffer
	writer := ipc.NewWriter(&buf, ipc.WithSchema(schema))
	if err := writer.Write(record); err != nil {
		return nil, 0, fmt.Errorf("failed to write arrow ipc record: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, 0, fmt.Errorf("failed to close arrow ipc writer: %w", err)
	}

	return buf.Bytes(), rowCount, nil
}

// RowsToJSON converts sql.Rows into a JSON array byte slice.
func (s *Serializer) RowsToJSON(rows *sql.Rows) ([]byte, int64, error) {
	colTypes, err := rows.ColumnTypes()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get column types: %w", err)
	}

	numCols := len(colTypes)
	colNames := make([]string, numCols)
	for i, ct := range colTypes {
		colNames[i] = ct.Name()
	}

	var results []map[string]any
	var rowCount int64
	var estimatedSize int64

	vals := make([]any, numCols)
	ptrs := make([]any, numCols)
	for i := range vals {
		ptrs[i] = &vals[i]
	}

	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return nil, 0, fmt.Errorf("failed to scan row: %w", err)
		}

		rowMap := make(map[string]any, numCols)
		for i, name := range colNames {
			val := vals[i]
			switch v := val.(type) {
			case string:
				rowMap[name] = v
				estimatedSize += int64(len(v))
			case []byte:
				rowMap[name] = string(v)
				estimatedSize += int64(len(v))
			case duckdb.Decimal:
				f := v.Float64()
				if math.IsNaN(f) || math.IsInf(f, 0) {
					rowMap[name] = nil
				} else {
					rowMap[name] = f
				}
				estimatedSize += 16
			case float64:
				if math.IsNaN(v) || math.IsInf(v, 0) {
					rowMap[name] = nil
				} else {
					rowMap[name] = v
				}
				estimatedSize += 16
			case float32:
				f := float64(v)
				if math.IsNaN(f) || math.IsInf(f, 0) {
					rowMap[name] = nil
				} else {
					rowMap[name] = v
				}
				estimatedSize += 16
			default:
				rowMap[name] = val
				estimatedSize += 16
			}
		}

		results = append(results, rowMap)
		rowCount++

		if estimatedSize > s.maxResultBytes {
			return nil, 0, fmt.Errorf("%w: exceeded %d bytes", ErrResultTooLarge, s.maxResultBytes)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("error reading rows: %w", err)
	}

	if results == nil {
		results = []map[string]any{}
	}

	jsonBytes, err := json.Marshal(results)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to marshal json: %w", err)
	}

	return jsonBytes, rowCount, nil
}
