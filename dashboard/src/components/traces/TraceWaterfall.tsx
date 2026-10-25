import React from 'react';
import { TraceSpanRow } from '../../types/telemetry';
import { Clock, Layers, AlertCircle, CheckCircle2 } from 'lucide-react';

interface TraceWaterfallProps {
  spans: TraceSpanRow[];
  onSelectSpan: (span: TraceSpanRow) => void;
  selectedSpanId: string | null;
}

const SERVICE_COLORS = [
  'bg-indigo-500 text-indigo-100',
  'bg-emerald-500 text-emerald-100',
  'bg-amber-500 text-amber-100',
  'bg-sky-500 text-sky-100',
  'bg-purple-500 text-purple-100',
  'bg-rose-500 text-rose-100',
];

export const TraceWaterfall: React.FC<TraceWaterfallProps> = ({
  spans,
  onSelectSpan,
  selectedSpanId,
}) => {
  if (spans.length === 0) {
    return (
      <div className="bg-slate-900 border border-slate-800 rounded-xl p-8 text-center text-slate-500">
        Select a trace on the left to inspect its waterfall execution tree.
      </div>
    );
  }

  // Calculate trace boundary timestamps
  let traceStart = Number(spans[0].start_time_unix_nano);
  let traceEnd = Number(spans[0].end_time_unix_nano);

  for (const s of spans) {
    const sStart = Number(s.start_time_unix_nano);
    const sEnd = Number(s.end_time_unix_nano);
    if (sStart < traceStart) traceStart = sStart;
    if (sEnd > traceEnd) traceEnd = sEnd;
  }

  const totalDurationNano = Math.max(traceEnd - traceStart, 1);
  const totalDurationMs = (totalDurationNano / 1_000_000).toFixed(2);

  // Assign deterministic color to service names
  const serviceColorMap = new Map<string, string>();
  let colorIdx = 0;
  for (const s of spans) {
    if (!serviceColorMap.has(s.service_name)) {
      serviceColorMap.set(s.service_name, SERVICE_COLORS[colorIdx % SERVICE_COLORS.length]);
      colorIdx++;
    }
  }

  return (
    <div className="bg-slate-900 border border-slate-800 rounded-xl overflow-hidden shadow-sm flex flex-col">
      {/* Waterfall Header */}
      <div className="border-b border-slate-800 px-4 py-3 bg-slate-950/50 flex items-center justify-between">
        <div className="flex items-center gap-3">
          <Layers className="w-4 h-4 text-indigo-400" />
          <span className="font-semibold text-sm text-slate-200">
            Trace Execution Waterfall ({spans.length} spans)
          </span>
        </div>
        <div className="flex items-center gap-3 text-xs text-slate-400 font-mono">
          <span className="flex items-center gap-1">
            <Clock className="w-3.5 h-3.5" /> Total Duration: {totalDurationMs} ms
          </span>
        </div>
      </div>

      {/* Waterfall Spans Table */}
      <div className="overflow-x-auto divide-y divide-slate-800/60 max-h-[620px] overflow-y-auto">
        {spans.map((span, idx) => {
          const sStart = Number(span.start_time_unix_nano);
          const sEnd = Number(span.end_time_unix_nano);
          const offsetPercent = Math.max(0, ((sStart - traceStart) / totalDurationNano) * 100);
          const widthPercent = Math.max(1, ((sEnd - sStart) / totalDurationNano) * 100);
          const rawDurationMs = (sEnd - sStart) / 1_000_000;
          const durationLabel = rawDurationMs >= 1000 ? `${(rawDurationMs / 1000).toFixed(2)} s` : `${rawDurationMs.toFixed(1)} ms`;
          const isSelected = span.span_id === selectedSpanId;
          const isError = span.status_code === 'ERROR';

          return (
            <div
              key={span.span_id || idx}
              onClick={() => onSelectSpan(span)}
              className={`px-4 py-2 flex items-center gap-4 hover:bg-slate-800/40 cursor-pointer transition text-xs ${
                isSelected ? 'bg-indigo-950/40 border-l-2 border-indigo-500' : ''
              }`}
            >
              {/* Span Metadata (Left Column) */}
              <div className="w-72 shrink-0 flex flex-col gap-0.5 truncate">
                <div className="flex items-center gap-2">
                  <span
                    className={`px-1.5 py-0.2 rounded text-[10px] font-medium ${
                      serviceColorMap.get(span.service_name) || 'bg-slate-700 text-slate-200'
                    }`}
                  >
                    {span.service_name}
                  </span>
                  <span className="font-medium text-slate-200 truncate">{span.span_name}</span>
                </div>
                <div className="flex items-center gap-2 text-[10px] text-slate-500">
                  <span className="uppercase">{span.span_kind}</span>
                  <span>•</span>
                  <span className={`font-mono ${rawDurationMs >= 5000 ? 'text-rose-400 font-bold' : ''}`}>
                    {durationLabel}
                  </span>
                  {isError && (
                    <span className="flex items-center gap-0.5 text-rose-400 font-semibold">
                      <AlertCircle className="w-3 h-3" /> Error
                    </span>
                  )}
                </div>
              </div>

              {/* Gantt Bar (Right Timeline Area) */}
              <div className="flex-1 relative h-6 bg-slate-950/60 rounded border border-slate-800/40 flex items-center px-1 overflow-hidden">
                <div
                  style={{
                    left: `${offsetPercent}%`,
                    width: `${widthPercent}%`,
                  }}
                  className={`absolute h-4 rounded transition-all flex items-center px-1 text-[9px] font-mono whitespace-nowrap overflow-hidden ${
                    isError
                      ? 'bg-rose-500 text-white'
                      : rawDurationMs >= 5000
                      ? 'bg-amber-500 text-slate-950 font-bold'
                      : 'bg-indigo-500/80 hover:bg-indigo-500 text-indigo-100'
                  }`}
                >
                  <span className="truncate">{durationLabel}</span>
                </div>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
};

