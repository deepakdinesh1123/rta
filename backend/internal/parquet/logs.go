package parquet

import (
	"encoding/json"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
)

// LogsToRecordBatch converts OpenTelemetry plog.Logs into an Apache Arrow RecordBatch.
func LogsToRecordBatch(alloc memory.Allocator, ld plog.Logs) (arrow.RecordBatch, error) {
	if alloc == nil {
		alloc = memory.NewGoAllocator()
	}

	builder := array.NewRecordBuilder(alloc, LogArrowSchema)
	defer builder.Release()

	schemaVersionBuilder := builder.Field(0).(*array.Int32Builder)
	timeBuilder := builder.Field(1).(*array.Int64Builder)
	observedTimeBuilder := builder.Field(2).(*array.Int64Builder)
	severityNumBuilder := builder.Field(3).(*array.Int32Builder)
	severityTextBuilder := builder.Field(4).(*array.StringBuilder)
	bodyStringBuilder := builder.Field(5).(*array.StringBuilder)
	bodyJSONBuilder := builder.Field(6).(*array.StringBuilder)
	serviceNameBuilder := builder.Field(7).(*array.StringBuilder)
	traceIDBuilder := builder.Field(8).(*array.StringBuilder)
	spanIDBuilder := builder.Field(9).(*array.StringBuilder)
	traceFlagsBuilder := builder.Field(10).(*array.Uint32Builder)
	resAttrBuilder := builder.Field(11).(*array.StringBuilder)
	logAttrBuilder := builder.Field(12).(*array.StringBuilder)
	scopeNameBuilder := builder.Field(13).(*array.StringBuilder)
	scopeVersionBuilder := builder.Field(14).(*array.StringBuilder)
	scopeAttrBuilder := builder.Field(15).(*array.StringBuilder)
	tokensBuilder := builder.Field(16).(*array.ListBuilder)
	tokenValueBuilder := tokensBuilder.ValueBuilder().(*array.StringBuilder)

	resLogs := ld.ResourceLogs()
	for i := 0; i < resLogs.Len(); i++ {
		rl := resLogs.At(i)
		resAttrs := rl.Resource().Attributes()

		serviceName := "unknown_service"
		if sn, ok := resAttrs.Get("service.name"); ok && sn.Str() != "" {
			serviceName = sn.Str()
		}
		resAttrJSON := mapToJSON(resAttrs)

		scopeLogs := rl.ScopeLogs()
		for j := 0; j < scopeLogs.Len(); j++ {
			sl := scopeLogs.At(j)
			scopeName := sl.Scope().Name()
			scopeVersion := sl.Scope().Version()
			scopeAttrJSON := mapToJSON(sl.Scope().Attributes())

			logs := sl.LogRecords()
			for k := 0; k < logs.Len(); k++ {
				lr := logs.At(k)

				schemaVersionBuilder.Append(LogSchemaVersion)

				timeNano := int64(lr.Timestamp())
				if timeNano == 0 {
					timeNano = int64(lr.ObservedTimestamp())
				}
				timeBuilder.Append(timeNano)
				observedTimeBuilder.Append(int64(lr.ObservedTimestamp()))

				severityNum := int32(lr.SeverityNumber())
				severityNumBuilder.Append(severityNum)

				sevText := lr.SeverityText()
				if sevText == "" {
					sevText = severityNumberToText(lr.SeverityNumber())
				}
				severityTextBuilder.Append(sevText)

				// Polymorphic body handling
				bodyStr, bodyJSON := extractLogBody(lr.Body())
				bodyStringBuilder.Append(bodyStr)
				tokensBuilder.Append(true)
				for _, tok := range TokenizeBody(bodyStr) {
					tokenValueBuilder.Append(tok)
				}
				if bodyJSON != "" {
					bodyJSONBuilder.Append(bodyJSON)
				} else {
					bodyJSONBuilder.AppendNull()
				}

				serviceNameBuilder.Append(serviceName)

				// Trace & Span correlation
				traceID := lr.TraceID().String()
				if lr.TraceID().IsEmpty() || traceID == "00000000000000000000000000000000" {
					traceIDBuilder.AppendNull()
				} else {
					traceIDBuilder.Append(traceID)
				}

				spanID := lr.SpanID().String()
				if lr.SpanID().IsEmpty() || spanID == "0000000000000000" {
					spanIDBuilder.AppendNull()
				} else {
					spanIDBuilder.Append(spanID)
				}

				traceFlagsBuilder.Append(uint32(lr.Flags()))
				resAttrBuilder.Append(resAttrJSON)
				logAttrBuilder.Append(mapToJSON(lr.Attributes()))

				if scopeName != "" {
					scopeNameBuilder.Append(scopeName)
				} else {
					scopeNameBuilder.AppendNull()
				}

				if scopeVersion != "" {
					scopeVersionBuilder.Append(scopeVersion)
				} else {
					scopeVersionBuilder.AppendNull()
				}

				scopeAttrBuilder.Append(scopeAttrJSON)
			}
		}
	}

	record := builder.NewRecordBatch()
	return record, nil
}

func extractLogBody(body pcommon.Value) (string, string) {
	switch body.Type() {
	case pcommon.ValueTypeStr:
		return body.Str(), ""
	case pcommon.ValueTypeMap, pcommon.ValueTypeSlice:
		raw := body.AsRaw()
		b, err := json.Marshal(raw)
		if err == nil {
			return body.AsString(), string(b)
		}
		return body.AsString(), ""
	case pcommon.ValueTypeEmpty:
		return "", ""
	default:
		return body.AsString(), ""
	}
}

func severityNumberToText(num plog.SeverityNumber) string {
	switch {
	case num >= 1 && num <= 4:
		return "TRACE"
	case num >= 5 && num <= 8:
		return "DEBUG"
	case num >= 9 && num <= 12:
		return "INFO"
	case num >= 13 && num <= 16:
		return "WARN"
	case num >= 17 && num <= 20:
		return "ERROR"
	case num >= 21 && num <= 24:
		return "FATAL"
	default:
		return "UNSPECIFIED"
	}
}

