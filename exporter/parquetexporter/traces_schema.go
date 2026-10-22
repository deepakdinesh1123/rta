package parquetexporter

import (
	"github.com/apache/arrow-go/v18/arrow"
)

const (
	// TraceSchemaVersion is the current schema version for trace Parquet files.
	TraceSchemaVersion int32 = 1
)

// TraceArrowSchema returns the Arrow schema for traces Parquet files.
var TraceArrowSchema = arrow.NewSchema(
	[]arrow.Field{
		{Name: "schema_version", Type: arrow.PrimitiveTypes.Int32, Nullable: false},
		{Name: "trace_id", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "span_id", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "parent_span_id", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "service_name", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "span_name", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "start_time_unix_nano", Type: arrow.PrimitiveTypes.Int64, Nullable: false},
		{Name: "end_time_unix_nano", Type: arrow.PrimitiveTypes.Int64, Nullable: false},
		{Name: "duration_nano", Type: arrow.PrimitiveTypes.Int64, Nullable: false},
		{Name: "span_kind", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "status_code", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "status_message", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "resource_attributes_json", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "span_attributes_json", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "events_json", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "links_json", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "scope_name", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "scope_version", Type: arrow.BinaryTypes.String, Nullable: true},
	},
	nil,
)

