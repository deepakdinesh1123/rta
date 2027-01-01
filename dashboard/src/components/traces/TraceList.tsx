import React, { useState } from 'react';
import { TraceSummary } from '@/types/telemetry';
import { Copy, Check } from 'lucide-react';
import { Card, CardHeader, CardTitle } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { cn } from '@/lib/utils';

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
    setTimeout(() => setCopiedId(null), 1500);
  };

  if (isLoading) {
    return (
      <Card className="p-8 text-center text-xs font-mono text-muted-foreground">
        Loading traces...
      </Card>
    );
  }

  if (traces.length === 0) {
    return (
      <Card className="p-8 text-center text-xs text-muted-foreground">
        No traces matching current filters.
      </Card>
    );
  }

  const maxDuration = Math.max(...traces.map((t) => Number(t.duration_ms || 0)), 0.1);

  return (
    <Card className="overflow-hidden flex flex-col">
      <CardHeader className="py-2">
        <CardTitle>Traces ({traces.length})</CardTitle>
        <span className="text-[10px] font-mono text-muted-foreground">Duration</span>
      </CardHeader>

      <div className="divide-y divide-border/70 max-h-[600px] overflow-y-auto">
        {traces.map((trace) => {
          const isSelected = trace.trace_id === selectedTraceId;
          const date = new Date(trace.start_time_nano / 1e6);
          const timeStr = isNaN(date.getTime()) ? '' : date.toLocaleTimeString();
          const durationBarWidth = Math.max(4, (Number(trace.duration_ms) / maxDuration) * 100);

          return (
            <div
              key={trace.trace_id}
              onClick={() => onSelectTrace(trace.trace_id)}
              className={cn(
                'px-3 py-2 cursor-pointer transition-colors text-xs flex items-center justify-between gap-3 hover:bg-accent/50 relative',
                isSelected && 'bg-accent border-l-2 border-l-primary'
              )}
            >
              <div className="flex flex-col gap-1 min-w-0 flex-1">
                <div className="flex items-center gap-2 min-w-0">
                  <span
                    className={cn(
                      'h-1.5 w-1.5 rounded-full shrink-0',
                      trace.has_error ? 'bg-red-500' : 'bg-emerald-500'
                    )}
                  />
                  <span className="font-medium text-foreground truncate">
                    {trace.root_span_name}
                  </span>
                  <Badge variant="secondary" className="shrink-0">
                    {trace.root_service}
                  </Badge>
                </div>

                <div className="flex items-center gap-1.5 text-[10px] text-muted-foreground font-mono tabular-nums">
                  <span className="truncate max-w-[84px]">{trace.trace_id}</span>
                  <button
                    onClick={(e) => handleCopyId(e, trace.trace_id)}
                    className="hover:text-foreground transition-colors cursor-pointer"
                    title="Copy Trace ID"
                  >
                    {copiedId === trace.trace_id ? (
                      <Check className="h-3 w-3 text-emerald-400" />
                    ) : (
                      <Copy className="h-3 w-3" />
                    )}
                  </button>
                  <span>·</span>
                  <span>{timeStr}</span>
                  <span>·</span>
                  <span>{trace.span_count} spans</span>
                </div>
              </div>

              <div className="flex flex-col items-end shrink-0 gap-1 w-24 font-mono tabular-nums">
                <span className="text-xs font-medium text-foreground">
                  {trace.duration_ms >= 1000
                    ? `${(trace.duration_ms / 1000).toFixed(2)} s`
                    : `${trace.duration_ms.toFixed(1)} ms`}
                </span>
                <div className="w-full bg-secondary rounded-sm h-1 overflow-hidden">
                  <div
                    className={cn('h-full', trace.has_error ? 'bg-red-500' : 'bg-primary/80')}
                    style={{ width: `${durationBarWidth}%` }}
                  />
                </div>
              </div>
            </div>
          );
        })}
      </div>
    </Card>
  );
};
