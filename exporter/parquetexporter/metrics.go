package parquetexporter

import (
	"encoding/json"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"go.opentelemetry.io/collector/pdata/pmetric"
)

type quantileRecord struct {
	Quantile float64 `json:"quantile"`
	Value    float64 `json:"value"`
}

// MetricsToRecordBatch converts OpenTelemetry pmetric.Metrics into an Apache Arrow RecordBatch.
func MetricsToRecordBatch(alloc memory.Allocator, md pmetric.Metrics) (arrow.RecordBatch, error) {
	if alloc == nil {
		alloc = memory.NewGoAllocator()
	}

	builder := array.NewRecordBuilder(alloc, MetricArrowSchema)
	defer builder.Release()

	schemaVersionBuilder := builder.Field(0).(*array.Int32Builder)
	metricNameBuilder := builder.Field(1).(*array.StringBuilder)
	metricDescBuilder := builder.Field(2).(*array.StringBuilder)
	metricUnitBuilder := builder.Field(3).(*array.StringBuilder)
	metricTypeBuilder := builder.Field(4).(*array.StringBuilder)
	timeBuilder := builder.Field(5).(*array.Int64Builder)
	startTimeBuilder := builder.Field(6).(*array.Int64Builder)
	valDoubleBuilder := builder.Field(7).(*array.Float64Builder)
	valIntBuilder := builder.Field(8).(*array.Int64Builder)
	serviceNameBuilder := builder.Field(9).(*array.StringBuilder)
	resAttrBuilder := builder.Field(10).(*array.StringBuilder)
	metricAttrBuilder := builder.Field(11).(*array.StringBuilder)
	isMonotonicBuilder := builder.Field(12).(*array.BooleanBuilder)
	temporalityBuilder := builder.Field(13).(*array.StringBuilder)
	histoCountBuilder := builder.Field(14).(*array.Uint64Builder)
	histoSumBuilder := builder.Field(15).(*array.Float64Builder)
	histoMinBuilder := builder.Field(16).(*array.Float64Builder)
	histoMaxBuilder := builder.Field(17).(*array.Float64Builder)
	histoBucketCountsBuilder := builder.Field(18).(*array.StringBuilder)
	histoBoundsBuilder := builder.Field(19).(*array.StringBuilder)
	scopeNameBuilder := builder.Field(20).(*array.StringBuilder)
	scopeVersionBuilder := builder.Field(21).(*array.StringBuilder)

	appendCommon := func(name, desc, unit, mType, serviceName, resAttrJSON, metricAttrJSON, scopeName, scopeVersion string, timeNano, startNano int64) {
		schemaVersionBuilder.Append(MetricSchemaVersion)
		metricNameBuilder.Append(name)

		if desc != "" {
			metricDescBuilder.Append(desc)
		} else {
			metricDescBuilder.AppendNull()
		}

		if unit != "" {
			metricUnitBuilder.Append(unit)
		} else {
			metricUnitBuilder.AppendNull()
		}

		metricTypeBuilder.Append(mType)
		timeBuilder.Append(timeNano)

		if startNano > 0 {
			startTimeBuilder.Append(startNano)
		} else {
			startTimeBuilder.AppendNull()
		}

		serviceNameBuilder.Append(serviceName)
		resAttrBuilder.Append(resAttrJSON)
		metricAttrBuilder.Append(metricAttrJSON)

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

	appendNumberDataPoint := func(dp pmetric.NumberDataPoint) {
		switch dp.ValueType() {
		case pmetric.NumberDataPointValueTypeDouble:
			valDoubleBuilder.Append(dp.DoubleValue())
			valIntBuilder.AppendNull()
		case pmetric.NumberDataPointValueTypeInt:
			valDoubleBuilder.AppendNull()
			valIntBuilder.Append(dp.IntValue())
		default:
			valDoubleBuilder.AppendNull()
			valIntBuilder.AppendNull()
		}
	}

	appendNullHistoFields := func() {
		histoCountBuilder.AppendNull()
		histoSumBuilder.AppendNull()
		histoMinBuilder.AppendNull()
		histoMaxBuilder.AppendNull()
		histoBucketCountsBuilder.AppendNull()
		histoBoundsBuilder.AppendNull()
	}

	resMetrics := md.ResourceMetrics()
	for i := 0; i < resMetrics.Len(); i++ {
		rm := resMetrics.At(i)
		resAttrs := rm.Resource().Attributes()

		serviceName := "unknown_service"
		if sn, ok := resAttrs.Get("service.name"); ok && sn.Str() != "" {
			serviceName = sn.Str()
		}
		resAttrJSON := mapToJSON(resAttrs)

		scopeMetrics := rm.ScopeMetrics()
		for j := 0; j < scopeMetrics.Len(); j++ {
			sm := scopeMetrics.At(j)
			scopeName := sm.Scope().Name()
			scopeVersion := sm.Scope().Version()

			metrics := sm.Metrics()
			for k := 0; k < metrics.Len(); k++ {
				metric := metrics.At(k)
				name := metric.Name()
				desc := metric.Description()
				unit := metric.Unit()

				switch metric.Type() {
				case pmetric.MetricTypeGauge:
					dps := metric.Gauge().DataPoints()
					for d := 0; d < dps.Len(); d++ {
						dp := dps.At(d)
						appendCommon(name, desc, unit, "GAUGE", serviceName, resAttrJSON, mapToJSON(dp.Attributes()), scopeName, scopeVersion, int64(dp.Timestamp()), int64(dp.StartTimestamp()))
						appendNumberDataPoint(dp)
						isMonotonicBuilder.AppendNull()
						temporalityBuilder.AppendNull()
						appendNullHistoFields()
					}

				case pmetric.MetricTypeSum:
					sum := metric.Sum()
					dps := sum.DataPoints()
					isMono := sum.IsMonotonic()
					temp := sum.AggregationTemporality().String()
					for d := 0; d < dps.Len(); d++ {
						dp := dps.At(d)
						appendCommon(name, desc, unit, "SUM", serviceName, resAttrJSON, mapToJSON(dp.Attributes()), scopeName, scopeVersion, int64(dp.Timestamp()), int64(dp.StartTimestamp()))
						appendNumberDataPoint(dp)
						isMonotonicBuilder.Append(isMono)
						temporalityBuilder.Append(temp)
						appendNullHistoFields()
					}

				case pmetric.MetricTypeHistogram:
					histo := metric.Histogram()
					dps := histo.DataPoints()
					temp := histo.AggregationTemporality().String()
					for d := 0; d < dps.Len(); d++ {
						dp := dps.At(d)
						appendCommon(name, desc, unit, "HISTOGRAM", serviceName, resAttrJSON, mapToJSON(dp.Attributes()), scopeName, scopeVersion, int64(dp.Timestamp()), int64(dp.StartTimestamp()))
						valDoubleBuilder.AppendNull()
						valIntBuilder.AppendNull()
						isMonotonicBuilder.AppendNull()
						temporalityBuilder.Append(temp)

						histoCountBuilder.Append(dp.Count())
						if dp.HasSum() {
							histoSumBuilder.Append(dp.Sum())
						} else {
							histoSumBuilder.AppendNull()
						}
						if dp.HasMin() {
							histoMinBuilder.Append(dp.Min())
						} else {
							histoMinBuilder.AppendNull()
						}
						if dp.HasMax() {
							histoMaxBuilder.Append(dp.Max())
						} else {
							histoMaxBuilder.AppendNull()
						}

						if dp.BucketCounts().Len() > 0 {
							b, _ := json.Marshal(dp.BucketCounts().AsRaw())
							histoBucketCountsBuilder.Append(string(b))
						} else {
							histoBucketCountsBuilder.AppendNull()
						}

						if dp.ExplicitBounds().Len() > 0 {
							b, _ := json.Marshal(dp.ExplicitBounds().AsRaw())
							histoBoundsBuilder.Append(string(b))
						} else {
							histoBoundsBuilder.AppendNull()
						}
					}

				case pmetric.MetricTypeExponentialHistogram:
					expHisto := metric.ExponentialHistogram()
					dps := expHisto.DataPoints()
					temp := expHisto.AggregationTemporality().String()
					for d := 0; d < dps.Len(); d++ {
						dp := dps.At(d)
						appendCommon(name, desc, unit, "EXP_HISTOGRAM", serviceName, resAttrJSON, mapToJSON(dp.Attributes()), scopeName, scopeVersion, int64(dp.Timestamp()), int64(dp.StartTimestamp()))
						valDoubleBuilder.AppendNull()
						valIntBuilder.AppendNull()
						isMonotonicBuilder.AppendNull()
						temporalityBuilder.Append(temp)

						histoCountBuilder.Append(dp.Count())
						if dp.HasSum() {
							histoSumBuilder.Append(dp.Sum())
						} else {
							histoSumBuilder.AppendNull()
						}
						if dp.HasMin() {
							histoMinBuilder.Append(dp.Min())
						} else {
							histoMinBuilder.AppendNull()
						}
						if dp.HasMax() {
							histoMaxBuilder.Append(dp.Max())
						} else {
							histoMaxBuilder.AppendNull()
						}

						histoBucketCountsBuilder.AppendNull()
						histoBoundsBuilder.AppendNull()
					}

				case pmetric.MetricTypeSummary:
					summary := metric.Summary()
					dps := summary.DataPoints()
					for d := 0; d < dps.Len(); d++ {
						dp := dps.At(d)
						appendCommon(name, desc, unit, "SUMMARY", serviceName, resAttrJSON, mapToJSON(dp.Attributes()), scopeName, scopeVersion, int64(dp.Timestamp()), int64(dp.StartTimestamp()))
						valDoubleBuilder.AppendNull()
						valIntBuilder.AppendNull()
						isMonotonicBuilder.AppendNull()
						temporalityBuilder.AppendNull()

						histoCountBuilder.Append(dp.Count())
						histoSumBuilder.Append(dp.Sum())
						histoMinBuilder.AppendNull()
						histoMaxBuilder.AppendNull()

						if dp.QuantileValues().Len() > 0 {
							quantiles := make([]quantileRecord, 0, dp.QuantileValues().Len())
							for q := 0; q < dp.QuantileValues().Len(); q++ {
								qv := dp.QuantileValues().At(q)
								quantiles = append(quantiles, quantileRecord{
									Quantile: qv.Quantile(),
									Value:    qv.Value(),
								})
							}
							b, _ := json.Marshal(quantiles)
							histoBucketCountsBuilder.Append(string(b))
						} else {
							histoBucketCountsBuilder.AppendNull()
						}
						histoBoundsBuilder.AppendNull()
					}
				}
			}
		}
	}

	record := builder.NewRecordBatch()
	return record, nil
}

