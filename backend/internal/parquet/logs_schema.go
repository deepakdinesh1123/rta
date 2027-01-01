package parquet

import (
	"github.com/apache/arrow-go/v18/arrow"
)

const (
	// LogSchemaVersion is the current schema version for log Parquet files.
	LogSchemaVersion int32 = 2
)

// LogArrowSchema returns the 17-column Arrow schema for logs Parquet files.
var LogArrowSchema = arrow.NewSchema(
	[]arrow.Field{
		{Name: "schema_version", Type: arrow.PrimitiveTypes.Int32, Nullable: false},
		{Name: "timestamp_unix_nano", Type: arrow.PrimitiveTypes.Int64, Nullable: false},
		{Name: "observed_timestamp_unix_nano", Type: arrow.PrimitiveTypes.Int64, Nullable: false},
		{Name: "severity_number", Type: arrow.PrimitiveTypes.Int32, Nullable: false},
		{Name: "severity_text", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "body_string", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "body_json", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "service_name", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "trace_id", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "span_id", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "trace_flags", Type: arrow.PrimitiveTypes.Uint32, Nullable: false},
		{Name: "resource_attributes_json", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "log_attributes_json", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "scope_name", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "scope_version", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "scope_attributes_json", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "body_tokens", Type: arrow.ListOf(arrow.BinaryTypes.String), Nullable: true},
	},
	nil,
)
