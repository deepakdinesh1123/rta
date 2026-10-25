import React, { useState } from 'react';
import { TraceSummary } from '../../types/telemetry';
import { Clock, Layers, AlertCircle, CheckCircle2, Copy, Check } from 'lucide-react';

interface TraceListProps {
  traces: TraceSummary[];
  selectedTraceId: string | null;
  onSelectTrace: (traceId: string) => void;
  isLoading: boolean;
}

export const TraceList: React.FC<TraceListProps> = ({
  traces,
  selectedTraceId,
  onSelectTrace,
  isLoading,
}) => {
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const handleCopyId = (e: React.MouseEvent, id: string) => {
    e.stopPropagation();
    navigator.clipboard.writeText(id);
    setCopiedId(id);
    setTimeout(() => setCopiedId(null), 2000);
  };

  if (isLoading) {
    return (
      <div className="bg-slate-900 border border-slate-800 rounded-xl p-8 text-center text-slate-500 text-xs">
        <div className="animate-spin w-5 h-5 border-2 border-indigo-500 border-t-transparent rounded-full mx-auto mb-2" />
        Scanning telemetry traces...
      </div>
    );
  }

  if (traces.length === 0) {
    return (
      <div className="bg-slate-900 border border-slate-800 rounded-xl p-8 text-center text-slate-500 text-xs">
        No traces found matching the current filters.
      </div>
    );
  }

  const maxDuration = Math.max(...traces.map((t) => Number(t.duration_ms || 0)), 0.1);

  return (
    <div className="bg-slate-900 border border-slate-800/80 rounded-xl overflow-hidden shadow-sm flex flex-col">
      <div className="px-3.5 py-2.5 border-b border-slate-800 bg-slate-950/60 flex items-center justify-between text-xs text-slate-400">
        <span className="font-semibold uppercase tracking-wider text-[10px]">
          Traces ({traces.length})
        </span>
        <span className="font-mono text-[10px]">Duration & Status</span>
      </div>

      <div className="divide-y divide-slate-800/60 max-h-[620px] overflow-y-auto">
        {traces.map((trace) => {
          const isSelected = trace.trace_id === selectedTraceId;
          const date = new Date(trace.start_time_nano / 1e6);
          const timeStr = isNaN(date.getTime()) ? '' : date.toLocaleTimeString();
          const durationBarWidth = Math.max(4, (Number(trace.duration_ms) / maxDuration) * 100);

          return (
            <div
              key={trace.trace_id}
              onClick={() => onSelectTrace(trace.trace_id)}
              className={`p-3 cursor-pointer transition text-xs flex items-center justify-between hover:bg-slate-800/50 relative group ${
                isSelected ? 'bg-indigo-950/40 border-l-2 border-indigo-500' : ''
              }`}
            >
              <div className="flex flex-col gap-1 min-w-0 pr-3 flex-1">
                <div className="flex items-center gap-2">
                  {trace.has_error ? (
                    <span className="w-1.5 h-1.5 rounded-full bg-rose-400 shrink-0" />
                  ) : (
                    <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 shrink-0" />
                  )}
                  <span className="font-semibold text-slate-200 truncate">
                    {trace.root_span_name}
                  </span>
                  <span className="px-1.5 py-0.2 bg-slate-800 rounded text-[10px] text-slate-300 font-mono">
                    {trace.root_service}
                  </span>
                </div>

                <div className="flex items-center gap-2 text-[10px] text-slate-500 font-mono">
                  <span className="truncate max-w-[90px]">{trace.trace_id}</span>
                  <button
                    onClick={(e) => handleCopyId(e, trace.trace_id)}
                    className="text-slate-500 hover:text-slate-300 transition"
                    title="Copy Trace ID"
                  >
                    {copiedId === trace.trace_id ? (
                      <Check className="w-3 h-3 text-emerald-400" />
                    ) : (
                      <Copy className="w-3 h-3" />
                    )}
                  </button>
                  <span>•</span>
                  <span>{timeStr}</span>
                  <span>•</span>
                  <span className="flex items-center gap-0.5">
                    <Layers className="w-3 h-3 text-slate-400" /> {trace.span_count} spans
                  </span>
                </div>
              </div>

              <div className="flex flex-col items-end shrink-0 gap-1.5 w-28">
                <span
                  className={`font-mono text-xs font-semibold ${
                    trace.duration_ms >= 5000
                      ? 'text-rose-400 font-bold'
                      : trace.duration_ms >= 1000
                      ? 'text-amber-300'
                      : 'text-slate-200'
                  }`}
                >
                  {trace.duration_ms >= 1000
                    ? `${(trace.duration_ms / 1000).toFixed(2)} s`
                    : `${trace.duration_ms.toFixed(1)} ms`}
                </span>

                <div className="w-full bg-slate-800/80 rounded-full h-1 overflow-hidden">
                  <div
                    className={`h-1 rounded-full ${
                      trace.has_error ? 'bg-rose-500' : 'bg-indigo-500'
                    }`}
                    style={{ width: `${durationBarWidth}%` }}
                  />
                </div>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
};
