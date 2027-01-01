import React from 'react';
import { TraceSpanRow } from '@/types/telemetry';
import { AlertTriangle, FileText } from 'lucide-react';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Separator } from '@/components/ui/separator';

interface SpanDrawerProps {
  span: TraceSpanRow | null;
  onClose: () => void;
  onNavigateToLogs?: (traceId: string) => void;
}

function parseJSON(str: string | null): Record<string, unknown> | unknown[] {
  if (!str) return {};
  try {
    return JSON.parse(str);
  } catch {
    return { raw: str };
  }
}

export const SpanDrawer: React.FC<SpanDrawerProps> = ({ span, onClose, onNavigateToLogs }) => {
  const spanAttrs = span ? (parseJSON(span.span_attributes_json) as Record<string, unknown>) : {};
  const resAttrs = span ? (parseJSON(span.resource_attributes_json) as Record<string, unknown>) : {};
  const events = span ? parseJSON(span.events_json) : [];

  return (
    <Sheet open={!!span} onOpenChange={(open) => !open && onClose()}>
      <SheetContent>
        {span && (
          <>
            <SheetHeader>
              <div className="flex items-center gap-2">
                <Badge variant={span.status_code === 'ERROR' ? 'destructive' : 'success'}>
                  {span.status_code}
                </Badge>
                <Badge variant="outline">{span.span_kind}</Badge>
              </div>
              <SheetTitle className="mt-1">{span.span_name}</SheetTitle>
              <SheetDescription>{span.service_name}</SheetDescription>
            </SheetHeader>

            <div className="flex-1 overflow-y-auto p-4 space-y-4 text-xs">
              {/* Identifiers */}
              <div className="rounded-sm border border-border bg-background p-3 space-y-1.5 font-mono text-[11px]">
                <div className="flex justify-between gap-2">
                  <span className="text-muted-foreground">Trace ID</span>
                  <span className="text-foreground truncate">{span.trace_id}</span>
                </div>
                <div className="flex justify-between gap-2">
                  <span className="text-muted-foreground">Span ID</span>
                  <span className="text-foreground">{span.span_id}</span>
                </div>
                {span.parent_span_id && (
                  <div className="flex justify-between gap-2">
                    <span className="text-muted-foreground">Parent ID</span>
                    <span className="text-muted-foreground">{span.parent_span_id}</span>
                  </div>
                )}
                <div className="flex justify-between gap-2">
                  <span className="text-muted-foreground">Duration</span>
                  <span className="text-foreground tabular-nums">
                    {(Number(span.duration_nano) / 1_000_000).toFixed(2)} ms
                  </span>
                </div>
              </div>

              {onNavigateToLogs && (
                <Button
                  variant="outline"
                  className="w-full"
                  onClick={() => onNavigateToLogs(span.trace_id)}
                >
                  <FileText className="h-3.5 w-3.5" />
                  View Correlated Logs
                </Button>
              )}

              {span.status_message && (
                <div className="rounded-sm border border-red-500/30 bg-red-500/10 p-3 text-red-300">
                  <div className="flex items-center gap-1.5 font-semibold mb-1 text-red-400">
                    <AlertTriangle className="h-3.5 w-3.5" />
                    Error Message
                  </div>
                  <p className="font-mono text-[11px] break-all">{span.status_message}</p>
                </div>
              )}

              <Separator />

              {/* Span Attributes */}
              <div>
                <div className="text-[11px] font-medium text-muted-foreground mb-1.5">
                  Span Attributes ({Object.keys(spanAttrs).length})
                </div>
                <div className="rounded-sm border border-border bg-background divide-y divide-border/60 font-mono text-[11px] max-h-56 overflow-y-auto">
                  {Object.keys(spanAttrs).length === 0 ? (
                    <div className="p-2.5 text-muted-foreground">None</div>
                  ) : (
                    Object.entries(spanAttrs).map(([k, v]) => (
                      <div key={k} className="px-2.5 py-1.5 flex justify-between gap-3">
                        <span className="text-muted-foreground shrink-0">{k}</span>
                        <span className="text-foreground break-all text-right">{String(v)}</span>
                      </div>
                    ))
                  )}
                </div>
              </div>

              {/* Resource Attributes */}
              <div>
                <div className="text-[11px] font-medium text-muted-foreground mb-1.5">
                  Resource Attributes ({Object.keys(resAttrs).length})
                </div>
                <div className="rounded-sm border border-border bg-background divide-y divide-border/60 font-mono text-[11px] max-h-48 overflow-y-auto">
                  {Object.keys(resAttrs).length === 0 ? (
                    <div className="p-2.5 text-muted-foreground">None</div>
                  ) : (
                    Object.entries(resAttrs).map(([k, v]) => (
                      <div key={k} className="px-2.5 py-1.5 flex justify-between gap-3">
                        <span className="text-muted-foreground shrink-0">{k}</span>
                        <span className="text-foreground break-all text-right">{String(v)}</span>
                      </div>
                    ))
                  )}
                </div>
              </div>

              {/* Timed Events */}
              {Array.isArray(events) && events.length > 0 && (
                <div>
                  <div className="text-[11px] font-medium text-muted-foreground mb-1.5">
                    Events ({events.length})
                  </div>
                  <div className="space-y-1.5">
                    {events.map((ev: any, idx: number) => (
                      <div
                        key={idx}
                        className="rounded-sm border border-border bg-background p-2.5 font-mono text-[11px]"
                      >
                        <div className="font-medium text-foreground">{ev.name}</div>
                        <div className="text-[10px] text-muted-foreground mt-0.5">
                          {new Date(ev.time_unix_nano / 1e6).toISOString()}
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>
          </>
        )}
      </SheetContent>
    </Sheet>
  );
};
