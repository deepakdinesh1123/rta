import React, { useEffect, useRef } from 'react';
import * as Plot from '@observablehq/plot';
import { MetricsDisplayConfig, UnitScaleConfig } from '@/db/sources';

interface MetricTimeSeriesProps {
  data: { timestamp_ms: number; service_name: string; value: number }[];
  metricName: string;
  metricUnit?: string;
  metricsConfig?: MetricsDisplayConfig;
}

function findUnitScale(unit: string | undefined, config?: MetricsDisplayConfig): UnitScaleConfig | undefined {
  const scales = config?.unit_scales;
  if (!scales || scales.length === 0) return undefined;

  const unitLower = (unit || '').trim().toLowerCase();
  if (unitLower) {
    const matched = scales.find((s) => s.units.some((u) => u.toLowerCase() === unitLower));
    if (matched) return matched;
  }
  return scales.find((s) => s.units.length === 0);
}

export function formatMetricValue(
  val: number,
  unit?: string,
  metricsConfig?: MetricsDisplayConfig
): string {
  if (val === null || val === undefined || Number.isNaN(val)) return '—';
  if (val === 0) return '0';

  const abs = Math.abs(val);
  const sign = val < 0 ? '-' : '';
  const unitLower = (unit || '').trim().toLowerCase();
  const scale = findUnitScale(unit, metricsConfig);

  if (scale && scale.steps.length > 0) {
    const multiplier = scale.unit_multipliers?.[unitLower] ?? 1;
    const baseVal = abs * multiplier;

    // Pick the largest step whose divisor <= baseVal (steps are ordered ascending by server)
    let chosen = scale.steps[0];
    for (const step of scale.steps) {
      if (baseVal >= step.divisor) {
        chosen = step;
      } else {
        break;
      }
    }

    const scaled = chosen.divisor > 0 ? baseVal / chosen.divisor : baseVal;
    const prefix = scale.prefix || '';
    let formatted: string;
    if (scaled < 0.01) {
      formatted = scaled.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 6 });
    } else if (scaled < 1) {
      formatted = scaled.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 4 });
    } else if (scaled >= 100 || Number.isInteger(scaled)) {
      formatted = Math.round(scaled).toLocaleString();
    } else if (scaled >= 10) {
      formatted = scaled.toFixed(1);
    } else {
      formatted = scaled.toFixed(2);
    }
    return `${sign}${prefix}${formatted}${chosen.suffix}`;
  }

  return Number.isInteger(val)
    ? val.toLocaleString()
    : val.toLocaleString(undefined, { maximumFractionDigits: 2 });
}

export const MetricTimeSeries: React.FC<MetricTimeSeriesProps> = ({
  data,
  metricName,
  metricUnit,
  metricsConfig,
}) => {
  const containerRef = useRef<HTMLDivElement>(null);

  const palette = metricsConfig?.series_colors?.length ? metricsConfig.series_colors : ['currentColor'];
  const primaryColor = palette[0];
  const distinctServices = Array.from(new Set(data.map((d) => d.service_name))).sort();
  const colorByService = new Map<string, string>(
    distinctServices.map((svc, idx) => [svc, palette[idx % palette.length]])
  );

  useEffect(() => {
    if (!containerRef.current || data.length === 0) return;
    containerRef.current.innerHTML = '';

    const isMultiService = distinctServices.length > 1;
    const yLabel = metricUnit ? `${metricName} (${metricUnit})` : metricName || null;

    const plot = Plot.plot({
      height: 280,
      marginTop: 22,
      marginRight: 28,
      marginBottom: 34,
      marginLeft: 68,
      style: {
        background: 'transparent',
        color: '#8b92a1',
        fontSize: '11px',
      },
      x: {
        type: 'time',
        label: null,
        grid: true,
      },
      y: {
        label: yLabel,
        grid: true,
        tickFormat: (v: number) => formatMetricValue(v, metricUnit, metricsConfig),
      },
      color: {
        domain: distinctServices,
        range: distinctServices.map((s) => colorByService.get(s) || primaryColor),
      },
      marks: [
        Plot.lineY(data, {
          x: (d) => new Date(d.timestamp_ms),
          y: 'value',
          stroke: isMultiService ? 'service_name' : primaryColor,
          strokeWidth: 1.75,
        }),
        !isMultiService
          ? Plot.areaY(data, {
              x: (d) => new Date(d.timestamp_ms),
              y: 'value',
              fill: primaryColor,
              fillOpacity: 0.1,
            })
          : null,
        Plot.dot(data, {
          x: (d) => new Date(d.timestamp_ms),
          y: 'value',
          stroke: isMultiService ? 'service_name' : primaryColor,
          fill: '#111217',
          strokeWidth: 1.5,
          r: 2.5,
          tip: true,
          title: (d) =>
            `${d.service_name}\n${new Date(d.timestamp_ms).toLocaleTimeString()}\n${formatMetricValue(d.value, metricUnit, metricsConfig)}`,
        }),
        Plot.ruleY([0], { stroke: '#22252d' }),
      ].filter(Boolean),
    });

    containerRef.current.appendChild(plot);
    return () => plot.remove();
  }, [data, metricName, metricUnit, metricsConfig]);

  const totalPoints = data.reduce((acc, d) => acc + ((d as any).point_count || 1), 0);

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <h3 className="text-xs font-semibold font-mono text-foreground">
          {metricName || 'Metric Series'}
        </h3>
        <span className="text-[11px] font-mono tabular-nums text-muted-foreground">
          {data.length} buckets · {totalPoints.toLocaleString()} points
        </span>
      </div>

      {data.length === 0 ? (
        <div className="h-64 flex items-center justify-center text-xs text-muted-foreground">
          No metric points in this time range.
        </div>
      ) : (
        <div ref={containerRef} className="w-full overflow-hidden" />
      )}

      {distinctServices.length > 1 && (
        <div className="flex flex-wrap items-center gap-3 pt-2 border-t border-border text-[11px] font-mono">
          {distinctServices.map((svc) => (
            <div key={svc} className="flex items-center gap-1.5">
              <span
                className="h-2 w-2 rounded-full"
                style={{ backgroundColor: colorByService.get(svc) }}
              />
              <span className="text-muted-foreground">{svc}</span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
};
