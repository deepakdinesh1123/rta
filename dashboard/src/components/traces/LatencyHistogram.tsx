import React, { useState } from 'react';

export interface LatencyBucketRow {
  bucket_order: number;
  bucket_label: string;
  min_ms: number;
  max_ms: number;
  status_code: string;
  count: number;
}

interface LatencyHistogramProps {
  data: LatencyBucketRow[];
  selectedBucket?: string | null;
  onSelectRange?: (minMs: number, maxMs: number, label: string) => void;
  onClearRange?: () => void;
}

interface AggregatedBucket {
  order: number;
  label: string;
  min_ms: number;
  max_ms: number;
  isIncident?: boolean;
  total: number;
  error: number;
  ok: number;
  unset: number;
}

const STANDARD_BUCKETS = [
  { order: 1, label: '< 5ms', min_ms: 0, max_ms: 5 },
  { order: 2, label: '5-10ms', min_ms: 5, max_ms: 10 },
  { order: 3, label: '10-25ms', min_ms: 10, max_ms: 25 },
  { order: 4, label: '25-50ms', min_ms: 25, max_ms: 50 },
  { order: 5, label: '50-100ms', min_ms: 50, max_ms: 100 },
  { order: 6, label: '100-250ms', min_ms: 100, max_ms: 250 },
  { order: 7, label: '250-500ms', min_ms: 250, max_ms: 500 },
  { order: 8, label: '500m-1s', min_ms: 500, max_ms: 1000 },
  { order: 9, label: '1-2.5s', min_ms: 1000, max_ms: 2500 },
  { order: 10, label: '2.5-5s', min_ms: 2500, max_ms: 5000 },
  { order: 11, label: '5-10s', min_ms: 5000, max_ms: 10000, isIncident: true },
  { order: 12, label: '> 10s', min_ms: 10000, max_ms: 999999 },
];

export const LatencyHistogram: React.FC<LatencyHistogramProps> = ({
  data,
  selectedBucket,
  onSelectRange,
  onClearRange,
}) => {
  const [useLogScale, setUseLogScale] = useState(true);
  const [hoveredBucket, setHoveredBucket] = useState<AggregatedBucket | null>(null);

  // Group incoming rows by standard bucket
  const aggregated: AggregatedBucket[] = STANDARD_BUCKETS.map((def) => {
    const rows = data.filter(
      (r) => r.bucket_order === def.order || r.bucket_label === def.label
    );
    let total = 0;
    let error = 0;
    let ok = 0;
    let unset = 0;

    for (const r of rows) {
      const c = Number(r.count) || 0;
      total += c;
      if (r.status_code === 'ERROR') error += c;
      else if (r.status_code === 'OK') ok += c;
      else unset += c;
    }

    return {
      ...def,
      total,
      error,
      ok,
      unset,
    };
  });

  const grandTotal = aggregated.reduce((acc, b) => acc + b.total, 0);
  const maxTotal = Math.max(...aggregated.map((b) => b.total), 1);
  const maxLog = Math.log10(maxTotal + 1);

  const formatNumber = (num: number): string => {
    if (num >= 1000000) return (num / 1000000).toFixed(1) + 'M';
    if (num >= 1000) return (num / 1000).toFixed(0) + 'k';
    return num.toString();
  };

  return (
    <div className="bg-slate-900 border border-slate-800 rounded-xl p-4 shadow-sm">
      {/* Header with Title, Scale Switcher, and Legends */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2 mb-3">
        <div className="flex items-center gap-3">
          <h3 className="text-xs font-semibold uppercase tracking-wider text-slate-300">
            Latency Distribution
          </h3>
          <span className="text-[11px] font-mono text-slate-500">
            {formatNumber(grandTotal)} Total Spans
          </span>
          {selectedBucket && (
            <span className="inline-flex items-center gap-1 text-[11px] font-mono px-2 py-0.5 rounded-full bg-indigo-500/20 text-indigo-300 border border-indigo-500/30">
              Filtered: {selectedBucket}
              <button
                onClick={onClearRange}
                className="hover:text-white font-bold ml-1"
                title="Clear filter"
              >
                ×
              </button>
            </span>
          )}
        </div>

        <div className="flex items-center gap-3 text-xs">
          {/* Status Legends */}
          <div className="flex items-center gap-2.5 text-[11px] text-slate-400">
            <span className="flex items-center gap-1">
              <span className="w-2.5 h-2.5 rounded-sm bg-emerald-500 inline-block" /> OK
            </span>
            <span className="flex items-center gap-1">
              <span className="w-2.5 h-2.5 rounded-sm bg-rose-500 inline-block" /> ERROR
            </span>
            <span className="flex items-center gap-1">
              <span className="w-2.5 h-2.5 rounded-sm bg-slate-600 inline-block" /> UNSET
            </span>
          </div>

          <div className="h-3.5 w-[1px] bg-slate-800 hidden sm:block" />

          {/* Scale Switcher */}
          <div className="flex items-center bg-slate-800 p-0.5 rounded-md border border-slate-700 text-[10px] font-mono">
            <button
              onClick={() => setUseLogScale(true)}
              className={`px-1.5 py-0.5 rounded transition ${
                useLogScale ? 'bg-indigo-600 text-white font-semibold' : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              Log
            </button>
            <button
              onClick={() => setUseLogScale(false)}
              className={`px-1.5 py-0.5 rounded transition ${
                !useLogScale ? 'bg-indigo-600 text-white font-semibold' : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              Linear
            </button>
          </div>
        </div>
      </div>

      {/* Main Histogram Canvas with dedicated Y-axis gutter */}
      <div className="flex gap-2 pt-3 pb-1">
        {/* Left Y-axis labels column (fixed width, right-aligned) */}
        <div className="w-12 shrink-0 flex flex-col justify-between pb-6 text-right text-[10px] font-mono text-slate-500 select-none pr-1">
          <span className="leading-none" title={maxTotal.toLocaleString()}>
            {formatNumber(maxTotal)}
          </span>
          <span className="leading-none text-slate-600">
            {useLogScale
              ? formatNumber(Math.round(Math.pow(10, maxLog * 0.5)))
              : formatNumber(Math.round(maxTotal * 0.5))}
          </span>
          <span className="leading-none text-slate-600">0</span>
        </div>

        {/* Plot Area with background grid lines and 12 bars */}
        <div className="flex-1 relative min-w-0">
          {/* Background horizontal grid lines */}
          <div className="absolute inset-0 flex flex-col justify-between pointer-events-none pb-6">
            <div className="border-b border-slate-800/80 w-full" />
            <div className="border-b border-slate-800/40 w-full border-dashed" />
            <div className="border-b border-slate-700/80 w-full" />
          </div>

          {/* 12 Columns Histogram */}
          <div className="grid grid-cols-12 gap-1.5 sm:gap-2 h-28 items-end relative z-10 pb-6">
          {aggregated.map((b) => {
            const isSelected = selectedBucket === b.label;
            const hasData = b.total > 0;

            // Compute total bar height percentage
            let heightPct = 0;
            if (hasData) {
              if (useLogScale) {
                const logVal = Math.log10(b.total + 1);
                heightPct = Math.max(6, Math.min(100, (logVal / maxLog) * 100));
              } else {
                heightPct = Math.max(4, Math.min(100, (b.total / maxTotal) * 100));
              }
            }

            // Stack fractions
            const errFrac = b.total > 0 ? b.error / b.total : 0;
            const okFrac = b.total > 0 ? b.ok / b.total : 0;
            const unsetFrac = b.total > 0 ? b.unset / b.total : 0;

            return (
              <div
                key={b.order}
                onClick={() => {
                  if (onSelectRange && hasData) {
                    if (isSelected && onClearRange) {
                      onClearRange();
                    } else {
                      onSelectRange(b.min_ms, b.max_ms, b.label);
                    }
                  }
                }}
                onMouseEnter={() => setHoveredBucket(b)}
                onMouseLeave={() => setHoveredBucket(null)}
                className={`group flex flex-col justify-end h-full relative cursor-pointer select-none rounded-t-sm transition-all ${
                  isSelected
                    ? 'ring-2 ring-indigo-400 bg-indigo-500/10'
                    : 'hover:bg-slate-800/50'
                }`}
              >
                {/* Stacked Bar */}
                <div
                  style={{ height: `${heightPct}%` }}
                  className={`w-full flex flex-col-reverse rounded-t overflow-hidden transition-all duration-200 ${
                    isSelected ? 'shadow-md shadow-indigo-500/30' : ''
                  }`}
                >
                  {/* UNSET segment */}
                  {unsetFrac > 0 && (
                    <div
                      style={{ height: `${unsetFrac * 100}%` }}
                      className="w-full bg-slate-600 group-hover:bg-slate-500 transition-colors"
                    />
                  )}
                  {/* OK segment */}
                  {okFrac > 0 && (
                    <div
                      style={{ height: `${okFrac * 100}%` }}
                      className="w-full bg-emerald-500 group-hover:bg-emerald-400 transition-colors"
                    />
                  )}
                  {/* ERROR segment */}
                  {errFrac > 0 && (
                    <div
                      style={{ height: `${errFrac * 100}%` }}
                      className="w-full bg-rose-500 group-hover:bg-rose-400 transition-colors animate-pulse"
                    />
                  )}
                </div>

                {/* X-axis Label below bar */}
                <div className="absolute -bottom-6 inset-x-0 text-center">
                  <span
                    className={`text-[9px] sm:text-[10px] font-mono whitespace-nowrap block truncate transition-colors ${
                      isSelected
                        ? 'text-indigo-400 font-bold'
                        : b.isIncident
                        ? 'text-rose-400 font-bold'
                        : 'text-slate-400 group-hover:text-slate-200'
                    }`}
                  >
                    {b.label}
                  </span>
                </div>
              </div>
            );
          })}
        </div>

        {/* Hover Tooltip Popover */}
        {hoveredBucket && (
          <div className="absolute top-2 right-4 bg-slate-950/95 border border-slate-700/80 rounded-lg p-2.5 shadow-xl text-xs z-30 pointer-events-none min-w-44 backdrop-blur-sm">
            <div className="flex items-center justify-between font-mono font-semibold text-slate-200 border-b border-slate-800 pb-1 mb-1.5">
              <span>{hoveredBucket.label}</span>
              {hoveredBucket.isIncident && (
                <span className="text-[10px] text-rose-400 bg-rose-500/10 px-1 rounded">
                  Incident
                </span>
              )}
            </div>
            <div className="space-y-0.5 text-[11px] font-mono">
              <div className="flex justify-between text-slate-300">
                <span>Total:</span>
                <span className="font-bold text-white">{hoveredBucket.total.toLocaleString()}</span>
              </div>
              {hoveredBucket.error > 0 && (
                <div className="flex justify-between text-rose-400">
                  <span>Errors:</span>
                  <span className="font-semibold">
                    {hoveredBucket.error.toLocaleString()} (
                    {((hoveredBucket.error / hoveredBucket.total) * 100).toFixed(1)}%)
                  </span>
                </div>
              )}
              {hoveredBucket.ok > 0 && (
                <div className="flex justify-between text-emerald-400">
                  <span>OK:</span>
                  <span>{hoveredBucket.ok.toLocaleString()}</span>
                </div>
              )}
              {hoveredBucket.unset > 0 && (
                <div className="flex justify-between text-slate-400">
                  <span>Unset:</span>
                  <span>{hoveredBucket.unset.toLocaleString()}</span>
                </div>
              )}
            </div>
            <div className="mt-1.5 pt-1 border-t border-slate-800/80 text-[10px] text-slate-500">
              Click to filter traces in this range
            </div>
          </div>
        )}
        </div>
      </div>
    </div>
  );
};
