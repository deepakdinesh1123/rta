import React, { useEffect, useRef } from 'react';
import * as Plot from '@observablehq/plot';

interface MetricTimeSeriesProps {
  data: { timestamp_ms: number; service_name: string; value: number }[];
  metricName: string;
}

const SERVICE_PALETTE: { [key: string]: string } = {
  'frontend-web': '#818cf8',
  'checkout-service': '#38bdf8',
  'payment-gateway': '#f43f5e',
  'auth-service': '#34d399',
  'inventory-api': '#fbbf24',
  'order-processor': '#a855f7',
  'shipping-service': '#fb923c',
  'recommendation-engine': '#ec4899',
};

export const MetricTimeSeries: React.FC<MetricTimeSeriesProps> = ({ data, metricName }) => {
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!containerRef.current || data.length === 0) return;

    containerRef.current.innerHTML = '';

    const distinctServices = Array.from(new Set(data.map((d) => d.service_name)));
    const isMultiService = distinctServices.length > 1;

    const plot = Plot.plot({
      height: 280,
      marginTop: 20,
      marginRight: 40,
      marginBottom: 35,
      marginLeft: 60,
      style: {
        background: 'transparent',
        color: '#94a3b8',
      },
      x: {
        type: 'time',
        label: 'Timestamp →',
        grid: true,
      },
      y: {
        label: `${metricName} →`,
        grid: true,
      },
      color: {
        domain: Object.keys(SERVICE_PALETTE),
        range: Object.values(SERVICE_PALETTE),
      },
      marks: [
        Plot.lineY(data, {
          x: (d) => new Date(d.timestamp_ms),
          y: 'value',
          stroke: isMultiService ? 'service_name' : '#6366f1',
          strokeWidth: 2,
        }),
        !isMultiService
          ? Plot.areaY(data, {
              x: (d) => new Date(d.timestamp_ms),
              y: 'value',
              fill: '#6366f1',
              fillOpacity: 0.12,
            })
          : null,
        Plot.dot(data, {
          x: (d) => new Date(d.timestamp_ms),
          y: 'value',
          stroke: isMultiService ? 'service_name' : '#818cf8',
          fill: '#1e1b4b',
          strokeWidth: 1.5,
          r: 3.5,
          tip: true,
        }),
        Plot.ruleY([0], { stroke: '#334155' }),
      ].filter(Boolean),
    });

    containerRef.current.appendChild(plot);

    return () => {
      plot.remove();
    };
  }, [data, metricName]);

  const distinctServices = Array.from(new Set(data.map((d) => d.service_name)));
  const totalPoints = data.reduce((acc, d) => acc + ((d as any).point_count || 1), 0);

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <h3 className="text-xs font-semibold uppercase tracking-wider text-slate-300 font-mono">
          {metricName || 'Metric Series'}
        </h3>
        <span className="text-xs text-slate-500 font-mono">
          {data.length} aggregated buckets ({totalPoints.toLocaleString()} data points)
        </span>
      </div>

      <div ref={containerRef} className="w-full overflow-hidden" />

      {/* Service Legends if multiple services */}
      {distinctServices.length > 1 && (
        <div className="flex flex-wrap items-center gap-3 pt-2 border-t border-slate-800/80 text-[11px] font-mono">
          <span className="text-slate-500">Series:</span>
          {distinctServices.map((svc) => (
            <div key={svc} className="flex items-center gap-1.5">
              <span
                className="w-2.5 h-2.5 rounded-full"
                style={{ backgroundColor: SERVICE_PALETTE[svc] || '#818cf8' }}
              />
              <span className="text-slate-300">{svc}</span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
};
