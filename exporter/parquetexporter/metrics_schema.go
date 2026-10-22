package parquetexporter

import (
	"github.com/apache/arrow-go/v18/arrow"
)

const (
	// MetricSchemaVersion is the current schema version for metrics Parquet files.
	MetricSchemaVersion int32 = 1
)

// MetricArrowSchema returns the Arrow schema for metrics Parquet files.
var MetricArrowSchema = arrow.NewSchema(
	[]arrow.Field{
		{Name: "schema_version", Type: arrow.PrimitiveTypes.Int32, Nullable: false},
		{Name: "metric_name", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "metric_description", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "metric_unit", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "metric_type", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "time_unix_nano", Type: arrow.PrimitiveTypes.Int64, Nullable: false},
		{Name: "start_time_unix_nano", Type: arrow.PrimitiveTypes.Int64, Nullable: true},
		{Name: "value_double", Type: arrow.PrimitiveTypes.Float64, Nullable: true},
		{Name: "value_int", Type: arrow.PrimitiveTypes.Int64, Nullable: true},
		{Name: "service_name", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "resource_attributes_json", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "metric_attributes_json", Type: arrow.BinaryTypes.String, Nullable: false},
		{Name: "is_monotonic", Type: arrow.FixedWidthTypes.Boolean, Nullable: true},
		{Name: "aggregation_temporality", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "histogram_count", Type: arrow.PrimitiveTypes.Uint64, Nullable: true},
		{Name: "histogram_sum", Type: arrow.PrimitiveTypes.Float64, Nullable: true},
		{Name: "histogram_min", Type: arrow.PrimitiveTypes.Float64, Nullable: true},
		{Name: "histogram_max", Type: arrow.PrimitiveTypes.Float64, Nullable: true},
		{Name: "histogram_bucket_counts_json", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "histogram_explicit_bounds_json", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "scope_name", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "scope_version", Type: arrow.BinaryTypes.String, Nullable: true},
	},
	nil,
)

