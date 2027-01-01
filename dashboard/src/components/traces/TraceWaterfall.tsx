import React from 'react';
import { TraceSpanRow } from '@/types/telemetry';
import { AlertCircle } from 'lucide-react';
import { Card, CardHeader, CardTitle } from '@/components/ui/card';
import { cn } from '@/lib/utils';

interface TraceWaterfallProps {
  spans: TraceSpanRow[];
  onSelectSpan: (span: TraceSpanRow) => void;
  selectedSpanId: string | null;
}

const SERVICE_DOT_COLORS = [
  '#3b82f6',
  '#10b981',
  '#f59e0b',
  '#06b6d4',
  '#a855f7',
  '#ec4899',
  '#84cc16',
  '#f97316',
];

function formatDuration(ms: number): string {
  return ms >= 1000 ? `${(ms / 1000).toFixed(2)} s` : `${ms.toFixed(1)} ms`;
}

export const TraceWaterfall: React.FC<TraceWaterfallProps> = ({
  spans,
  onSelectSpan,
  selectedSpanId,
}) => {
  if (spans.length === 0) {
    return (
      <Card className="p-8 text-center text-xs text-muted-foreground">
        Select a trace on the left to inspect its span waterfall.
      </Card>
    );
  }

  let traceStart = Number(spans[0].start_time_unix_nano);
  let traceEnd = Number(spans[0].end_time_unix_nano);

  for (const s of spans) {
    const sStart = Number(s.start_time_unix_nano);
    const sEnd = Number(s.end_time_unix_nano);
    if (sStart < traceStart) traceStart = sStart;
    if (sEnd > traceEnd) traceEnd = sEnd;
  }

  const totalDurationNano = Math.max(traceEnd - traceStart, 1);
  const totalDurationMs = totalDurationNano / 1_000_000;

  const serviceColorMap = new Map<string, string>();
  let colorIdx = 0;
  for (const s of spans) {
    if (!serviceColorMap.has(s.service_name)) {
      serviceColorMap.set(s.service_name, SERVICE_DOT_COLORS[colorIdx % SERVICE_DOT_COLORS.length]);
      colorIdx++;
    }
  }

  return (
    <Card className="overflow-hidden flex flex-col">
      <CardHeader className="py-2">
        <CardTitle>Trace Waterfall ({spans.length} spans)</CardTitle>
        <span className="text-[11px] font-mono tabular-nums text-muted-foreground">
          Total: {formatDuration(totalDurationMs)}
        </span>
      </CardHeader>

      {/* Time Ruler Header */}
      <div className="flex items-center gap-3 border-b border-border bg-muted/40 px-3 py-1 text-[10px] font-mono tabular-nums text-muted-foreground">
        <div className="w-64 shrink-0">Service / Operation</div>
        <div className="flex-1 flex justify-between">
          <span>0 ms</span>
          <span>{formatDuration(totalDurationMs * 0.25)}</span>
          <span>{formatDuration(totalDurationMs * 0.5)}</span>
          <span>{formatDuration(totalDurationMs * 0.75)}</span>
          <span>{formatDuration(totalDurationMs)}</span>
        </div>
      </div>

      {/* Spans Rows */}
      <div className="divide-y divide-border/60 max-h-[572px] overflow-y-auto">
        {spans.map((span, idx) => {
          const sStart = Number(span.start_time_unix_nano);
          const sEnd = Number(span.end_time_unix_nano);
          const offsetPercent = Math.max(0, ((sStart - traceStart) / totalDurationNano) * 100);
          const widthPercent = Math.max(0.8, ((sEnd - sStart) / totalDurationNano) * 100);
          const rawDurationMs = (sEnd - sStart) / 1_000_000;
          const durationLabel = formatDuration(rawDurationMs);
          const isSelected = span.span_id === selectedSpanId;
          const isError = span.status_code === 'ERROR';
          const serviceColor = serviceColorMap.get(span.service_name) || '#3b82f6';

          return (
            <div
              key={span.span_id || idx}
              onClick={() => onSelectSpan(span)}
              className={cn(
                'px-3 py-1.5 flex items-center gap-3 hover:bg-accent/50 cursor-pointer transition-colors text-xs',
                isSelected && 'bg-accent border-l-2 border-l-primary'
              )}
            >
              {/* Left: Service & Span Name */}
              <div className="w-64 shrink-0 min-w-0">
                <div className="flex items-center gap-1.5 min-w-0">
                  <span
                    className="h-2 w-2 rounded-full shrink-0"
                    style={{ backgroundColor: serviceColor }}
                  />
                  <span className="text-[11px] font-mono text-muted-foreground shrink-0">
                    {span.service_name}
                  </span>
                  <span className="text-foreground truncate font-medium" title={span.span_name}>
                    {span.span_name}
                  </span>
                </div>
                <div className="flex items-center gap-1.5 pl-3.5 text-[10px] font-mono text-muted-foreground">
                  <span className="uppercase">{span.span_kind}</span>
                  <span>·</span>
                  <span className="tabular-nums">{durationLabel}</span>
                  {isError && (
                    <span className="inline-flex items-center gap-0.5 text-red-400">
                      <AlertCircle className="h-3 w-3" /> ERROR
                    </span>
                  )}
                </div>
              </div>

              {/* Right: Timeline Bar */}
              <div className="flex-1 relative h-5 bg-background rounded-[2px] border border-border/60 overflow-hidden">
                {/* Quarter guide lines */}
                <div className="absolute inset-0 grid grid-cols-4 pointer-events-none">
                  <div className="border-r border-border/30" />
                  <div className="border-r border-border/30" />
                  <div className="border-r border-border/30" />
                </div>

                <div
                  style={{
                    left: `${offsetPercent}%`,
                    width: `${widthPercent}%`,
                    backgroundColor: isError ? '#ef4444' : serviceColor,
                  }}
                  className="absolute top-0.5 bottom-0.5 rounded-[2px] flex items-center px-1 text-[9px] font-mono tabular-nums text-white whitespace-nowrap overflow-hidden opacity-90 hover:opacity-100"
                >
                  {widthPercent > 10 && <span className="truncate">{durationLabel}</span>}
                </div>
              </div>
            </div>
          );
        })}
      </div>
    </Card>
  );
};
