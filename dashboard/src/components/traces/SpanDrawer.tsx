import React from 'react';
import { TraceSpanRow } from '../../types/telemetry';
import { X, Tag, Server, Clock, AlertTriangle, FileText } from 'lucide-react';

interface SpanDrawerProps {
  span: TraceSpanRow | null;
  onClose: () => void;
  onNavigateToLogs?: (traceId: string) => void;
}

export const SpanDrawer: React.FC<SpanDrawerProps> = ({ span, onClose, onNavigateToLogs }) => {
  if (!span) return null;

  const parseJSON = (str: string | null) => {
    if (!str) return {};
    try {
      return JSON.parse(str);
    } catch {
      return { raw: str };
    }
  };

  const spanAttrs = parseJSON(span.span_attributes_json);
  const resAttrs = parseJSON(span.resource_attributes_json);
  const events = parseJSON(span.events_json);

  return (
    <div className="fixed inset-y-0 right-0 w-96 bg-slate-900 border-l border-slate-800 shadow-2xl z-40 flex flex-col">
      {/* Drawer Header */}
      <div className="p-4 border-b border-slate-800 flex items-center justify-between bg-slate-950/60">
        <div>
          <span className="text-[10px] uppercase font-semibold text-indigo-400">Span Details</span>
          <h2 className="text-sm font-bold text-white truncate max-w-[280px]">
            {span.span_name}
          </h2>
        </div>
        <button
          onClick={onClose}
          className="p-1 rounded hover:bg-slate-800 text-slate-400 hover:text-slate-200 transition"
        >
          <X className="w-4 h-4" />
        </button>
      </div>

      {/* Drawer Content */}
      <div className="flex-1 overflow-y-auto p-4 space-y-4 text-xs">
        {/* Core Identifiers */}
        <div className="bg-slate-950 p-3 rounded-lg border border-slate-800 space-y-1.5 font-mono text-[11px]">
          <div className="flex justify-between">
            <span className="text-slate-500">Service:</span>
            <span className="text-slate-200 font-sans font-medium">{span.service_name}</span>
          </div>
          <div className="flex justify-between">
            <span className="text-slate-500">Trace ID:</span>
            <span className="text-indigo-400 truncate max-w-[180px]">{span.trace_id}</span>
          </div>
          <div className="flex justify-between">
            <span className="text-slate-500">Span ID:</span>
            <span className="text-slate-300">{span.span_id}</span>
          </div>
          {span.parent_span_id && (
            <div className="flex justify-between">
              <span className="text-slate-500">Parent ID:</span>
              <span className="text-slate-400">{span.parent_span_id}</span>
            </div>
          )}
          <div className="flex justify-between">
            <span className="text-slate-500">Kind / Status:</span>
            <span className="text-slate-300">
              {span.span_kind} • <span className={span.status_code === 'ERROR' ? 'text-rose-400' : 'text-emerald-400'}>{span.status_code}</span>
            </span>
          </div>
        </div>

        {onNavigateToLogs && (
          <button
            onClick={() => onNavigateToLogs(span.trace_id)}
            className="w-full flex items-center justify-center gap-2 py-2 px-3 bg-indigo-600/20 hover:bg-indigo-600/30 text-indigo-300 border border-indigo-500/40 rounded-lg text-xs font-mono font-medium transition-colors"
          >
            <FileText className="w-3.5 h-3.5" />
            <span>View Correlated Logs</span>
          </button>
        )}

        {/* Error message if present */}
        {span.status_message && (
          <div className="bg-rose-500/10 border border-rose-500/30 p-3 rounded-lg text-rose-300">
            <div className="flex items-center gap-1.5 font-semibold mb-1 text-rose-400">
              <AlertTriangle className="w-3.5 h-3.5" />
              Error Description
            </div>
            <p className="font-mono text-[11px]">{span.status_message}</p>
          </div>
        )}

        {/* Span Attributes */}
        <div>
          <div className="flex items-center gap-1.5 text-slate-400 font-semibold mb-2">
            <Tag className="w-3.5 h-3.5 text-indigo-400" />
            Span Attributes
          </div>
          <div className="bg-slate-950 rounded-lg border border-slate-800 p-2 font-mono text-[11px] max-h-48 overflow-y-auto">
            {Object.keys(spanAttrs).length === 0 ? (
              <span className="text-slate-600">None</span>
            ) : (
              Object.entries(spanAttrs).map(([k, v]) => (
                <div key={k} className="py-1 border-b border-slate-900 last:border-0 flex justify-between gap-2">
                  <span className="text-slate-500 shrink-0">{k}:</span>
                  <span className="text-slate-300 truncate text-right">{String(v)}</span>
                </div>
              ))
            )}
          </div>
        </div>

        {/* Resource Attributes */}
        <div>
          <div className="flex items-center gap-1.5 text-slate-400 font-semibold mb-2">
            <Server className="w-3.5 h-3.5 text-emerald-400" />
            Resource Attributes
          </div>
          <div className="bg-slate-950 rounded-lg border border-slate-800 p-2 font-mono text-[11px] max-h-48 overflow-y-auto">
            {Object.entries(resAttrs).map(([k, v]) => (
              <div key={k} className="py-1 border-b border-slate-900 last:border-0 flex justify-between gap-2">
                <span className="text-slate-500 shrink-0">{k}:</span>
                <span className="text-slate-300 truncate text-right">{String(v)}</span>
              </div>
            ))}
          </div>
        </div>

        {/* Events */}
        {Array.isArray(events) && events.length > 0 && (
          <div>
            <div className="flex items-center gap-1.5 text-slate-400 font-semibold mb-2">
              <Clock className="w-3.5 h-3.5 text-amber-400" />
              Timed Events ({events.length})
            </div>
            <div className="space-y-2">
              {events.map((ev: any, idx: number) => (
                <div key={idx} className="bg-slate-950 p-2.5 rounded border border-slate-800 font-mono text-[10px]">
                  <div className="font-semibold text-slate-200">{ev.name}</div>
                  <div className="text-slate-500">{new Date(ev.time_unix_nano / 1e6).toISOString()}</div>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
    </div>
  );
};

