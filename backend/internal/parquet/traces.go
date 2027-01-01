package parquet

import (
	"encoding/json"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
)

type eventRecord struct {
	TimeUnixNano int64                  `json:"time_unix_nano"`
	Name         string                 `json:"name"`
	Attributes   map[string]interface{} `json:"attributes,omitempty"`
}

type linkRecord struct {
	TraceID    string                 `json:"trace_id"`
	SpanID     string                 `json:"span_id"`
	TraceState string                 `json:"trace_state,omitempty"`
	Attributes map[string]interface{} `json:"attributes,omitempty"`
}

// TracesToRecordBatch converts OpenTelemetry ptrace.Traces into an Apache Arrow RecordBatch.
func TracesToRecordBatch(alloc memory.Allocator, td ptrace.Traces) (arrow.RecordBatch, error) {
	if alloc == nil {
		alloc = memory.NewGoAllocator()
	}

	builder := array.NewRecordBuilder(alloc, TraceArrowSchema)
	defer builder.Release()

	schemaVersionBuilder := builder.Field(0).(*array.Int32Builder)
	traceIDBuilder := builder.Field(1).(*array.StringBuilder)
	spanIDBuilder := builder.Field(2).(*array.StringBuilder)
	parentSpanIDBuilder := builder.Field(3).(*array.StringBuilder)
	serviceNameBuilder := builder.Field(4).(*array.StringBuilder)
	spanNameBuilder := builder.Field(5).(*array.StringBuilder)
	startTimeBuilder := builder.Field(6).(*array.Int64Builder)
	endTimeBuilder := builder.Field(7).(*array.Int64Builder)
	durationBuilder := builder.Field(8).(*array.Int64Builder)
	spanKindBuilder := builder.Field(9).(*array.StringBuilder)
	statusCodeBuilder := builder.Field(10).(*array.StringBuilder)
	statusMsgBuilder := builder.Field(11).(*array.StringBuilder)
	resAttrBuilder := builder.Field(12).(*array.StringBuilder)
	spanAttrBuilder := builder.Field(13).(*array.StringBuilder)
	eventsBuilder := builder.Field(14).(*array.StringBuilder)
	linksBuilder := builder.Field(15).(*array.StringBuilder)
	scopeNameBuilder := builder.Field(16).(*array.StringBuilder)
	scopeVersionBuilder := builder.Field(17).(*array.StringBuilder)

	resSpans := td.ResourceSpans()
	for i := 0; i < resSpans.Len(); i++ {
		rs := resSpans.At(i)
		resAttrs := rs.Resource().Attributes()

		serviceName := "unknown_service"
		if sn, ok := resAttrs.Get("service.name"); ok && sn.Str() != "" {
			serviceName = sn.Str()
		}
		resAttrJSON := mapToJSON(resAttrs)

		scopeSpans := rs.ScopeSpans()
		for j := 0; j < scopeSpans.Len(); j++ {
			ss := scopeSpans.At(j)
			scopeName := ss.Scope().Name()
			scopeVersion := ss.Scope().Version()

			spans := ss.Spans()
			for k := 0; k < spans.Len(); k++ {
				span := spans.At(k)

				schemaVersionBuilder.Append(TraceSchemaVersion)
				traceIDBuilder.Append(span.TraceID().String())
				spanIDBuilder.Append(span.SpanID().String())

				parentSpanID := span.ParentSpanID().String()
				if span.ParentSpanID().IsEmpty() || parentSpanID == "0000000000000000" {
					parentSpanIDBuilder.AppendNull()
				} else {
					parentSpanIDBuilder.Append(parentSpanID)
				}

				serviceNameBuilder.Append(serviceName)
				spanNameBuilder.Append(span.Name())

				startNano := int64(span.StartTimestamp())
				endNano := int64(span.EndTimestamp())
				durationNano := endNano - startNano
				if durationNano < 0 {
					durationNano = 0
				}
				startTimeBuilder.Append(startNano)
				endTimeBuilder.Append(endNano)
				durationBuilder.Append(durationNano)

				spanKindBuilder.Append(spanKindToString(span.Kind()))
				statusCodeBuilder.Append(statusCodeToString(span.Status().Code()))

				if span.Status().Message() != "" {
					statusMsgBuilder.Append(span.Status().Message())
				} else {
					statusMsgBuilder.AppendNull()
				}

				resAttrBuilder.Append(resAttrJSON)
				spanAttrBuilder.Append(mapToJSON(span.Attributes()))

				if span.Events().Len() > 0 {
					eventsBuilder.Append(eventsToJSON(span.Events()))
				} else {
					eventsBuilder.AppendNull()
				}

				if span.Links().Len() > 0 {
					linksBuilder.Append(linksToJSON(span.Links()))
				} else {
					linksBuilder.AppendNull()
				}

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
			}
		}
	}

	record := builder.NewRecordBatch()
	return record, nil
}

func mapToJSON(m pcommon.Map) string {
	if m.Len() == 0 {
		return "{}"
	}
	raw := m.AsRaw()
	b, err := json.Marshal(raw)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func eventsToJSON(events ptrace.SpanEventSlice) string {
	records := make([]eventRecord, 0, events.Len())
	for i := 0; i < events.Len(); i++ {
		ev := events.At(i)
		records = append(records, eventRecord{
			TimeUnixNano: int64(ev.Timestamp()),
			Name:         ev.Name(),
			Attributes:   ev.Attributes().AsRaw(),
		})
	}
	b, err := json.Marshal(records)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func linksToJSON(links ptrace.SpanLinkSlice) string {
	records := make([]linkRecord, 0, links.Len())
	for i := 0; i < links.Len(); i++ {
		link := links.At(i)
		records = append(records, linkRecord{
			TraceID:    link.TraceID().String(),
			SpanID:     link.SpanID().String(),
			TraceState: link.TraceState().AsRaw(),
			Attributes: link.Attributes().AsRaw(),
		})
	}
	b, err := json.Marshal(records)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func spanKindToString(kind ptrace.SpanKind) string {
	switch kind {
	case ptrace.SpanKindInternal:
		return "INTERNAL"
	case ptrace.SpanKindServer:
		return "SERVER"
	case ptrace.SpanKindClient:
		return "CLIENT"
	case ptrace.SpanKindProducer:
		return "PRODUCER"
	case ptrace.SpanKindConsumer:
		return "CONSUMER"
	default:
		return "UNSPECIFIED"
	}
}

func statusCodeToString(code ptrace.StatusCode) string {
	switch code {
	case ptrace.StatusCodeOk:
		return "OK"
	case ptrace.StatusCodeError:
		return "ERROR"
	default:
		return "UNSET"
	}
}

