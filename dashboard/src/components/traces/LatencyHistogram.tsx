import React, { useState } from 'react';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';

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
  total: number;
  error: number;
  ok: number;
}

export const LatencyHistogram: React.FC<LatencyHistogramProps> = ({
  data,
  selectedBucket,
  onSelectRange,
  onClearRange,
}) => {
  const [scale, setScale] = useState<'log' | 'linear'>('log');
  const [hoveredBucket, setHoveredBucket] = useState<AggregatedBucket | null>(null);

  const bucketMap = new Map<number, AggregatedBucket>();
  for (const r of data) {
    const order = Number(r.bucket_order);
    let bucket = bucketMap.get(order);
    if (!bucket) {
      bucket = {
        order,
        label: r.bucket_label,
        min_ms: Number(r.min_ms),
        max_ms: Number(r.max_ms),
        total: 0,
        error: 0,
        ok: 0,
      };
      bucketMap.set(order, bucket);
    }
    const c = Number(r.count) || 0;
    bucket.total += c;
    if (r.status_code === 'ERROR') {
      bucket.error += c;
    } else {
      bucket.ok += c;
    }
  }
  const aggregated = Array.from(bucketMap.values()).sort((a, b) => a.order - b.order);

  const grandTotal = aggregated.reduce((acc, b) => acc + b.total, 0);
  const maxTotal = Math.max(...aggregated.map((b) => b.total), 1);
  const maxLog = Math.log10(maxTotal + 1);

  const formatNumber = (num: number): string => {
    if (num >= 1_000_000) return `${(num / 1_000_000).toFixed(1)}M`;
    if (num >= 1_000) return `${(num / 1_000).toFixed(0)}k`;
    return String(num);
  };

  return (
    <Card>
      <CardHeader className="py-2">
        <div className="flex items-center gap-2.5 flex-wrap">
          <CardTitle>Latency Distribution</CardTitle>
          <span className="text-[11px] font-mono tabular-nums text-muted-foreground">
            {formatNumber(grandTotal)} spans
          </span>
          {selectedBucket && (
            <Badge variant="default" className="gap-1">
              {selectedBucket}
              <button
                onClick={onClearRange}
                className="ml-0.5 hover:text-foreground cursor-pointer"
                title="Clear bucket filter"
              >
                ×
              </button>
            </Badge>
          )}
        </div>

        <div className="flex items-center gap-3">
          <div className="hidden sm:flex items-center gap-2.5 text-[11px] text-muted-foreground">
            <span className="flex items-center gap-1">
              <span className="h-2 w-2 rounded-[2px] bg-primary/80" /> OK
            </span>
            <span className="flex items-center gap-1">
              <span className="h-2 w-2 rounded-[2px] bg-red-500" /> Error
            </span>
          </div>

          <Tabs value={scale} onValueChange={(v) => setScale(v as 'log' | 'linear')}>
            <TabsList className="h-6">
              <TabsTrigger value="log" className="text-[10px] px-2">Log</TabsTrigger>
              <TabsTrigger value="linear" className="text-[10px] px-2">Linear</TabsTrigger>
            </TabsList>
          </Tabs>
        </div>
      </CardHeader>

      <CardContent className="pt-3 pb-2">
        <div className="flex gap-2">
          {/* Y-Axis */}
          <div className="w-10 shrink-0 flex flex-col justify-between pb-5 text-right text-[10px] font-mono tabular-nums text-muted-foreground select-none">
            <span>{formatNumber(maxTotal)}</span>
            <span>
              {scale === 'log'
                ? formatNumber(Math.round(Math.pow(10, maxLog * 0.5)))
                : formatNumber(Math.round(maxTotal * 0.5))}
            </span>
            <span>0</span>
          </div>

          {/* Plot Area */}
          <div className="flex-1 relative min-w-0">
            <div className="absolute inset-0 flex flex-col justify-between pointer-events-none pb-5">
              <div className="border-b border-border/70 w-full" />
              <div className="border-b border-border/40 border-dashed w-full" />
              <div className="border-b border-border w-full" />
            </div>

            <div
              style={{
                gridTemplateColumns: `repeat(${Math.max(aggregated.length, 1)}, minmax(0, 1fr))`,
              }}
              className="grid gap-1.5 h-24 items-end relative z-10 pb-5"
            >
              {aggregated.map((b) => {
                const isSelected = selectedBucket === b.label;
                const hasData = b.total > 0;

                let heightPct = 0;
                if (hasData) {
                  if (scale === 'log') {
                    heightPct = Math.max(6, Math.min(100, (Math.log10(b.total + 1) / maxLog) * 100));
                  } else {
                    heightPct = Math.max(4, Math.min(100, (b.total / maxTotal) * 100));
                  }
                }

                const errFrac = b.total > 0 ? b.error / b.total : 0;
                const okFrac = b.total > 0 ? b.ok / b.total : 0;

                return (
                  <div
                    key={b.order}
                    onClick={() => {
                      if (onSelectRange && hasData) {
                        if (isSelected && onClearRange) onClearRange();
                        else onSelectRange(b.min_ms, b.max_ms, b.label);
                      }
                    }}
                    onMouseEnter={() => setHoveredBucket(b)}
                    onMouseLeave={() => setHoveredBucket(null)}
                    className={`group flex flex-col justify-end h-full relative cursor-pointer select-none rounded-t-[2px] transition-colors ${
                      isSelected ? 'bg-primary/10 ring-1 ring-primary' : 'hover:bg-accent/50'
                    }`}
                  >
                    <div
                      style={{ height: `${heightPct}%` }}
                      className="w-full flex flex-col-reverse rounded-t-[2px] overflow-hidden"
                    >
                      {okFrac > 0 && (
                        <div
                          style={{ height: `${okFrac * 100}%` }}
                          className="w-full bg-primary/75 group-hover:bg-primary transition-colors"
                        />
                      )}
                      {errFrac > 0 && (
                        <div
                          style={{ height: `${errFrac * 100}%` }}
                          className="w-full bg-red-500 group-hover:bg-red-400 transition-colors"
                        />
                      )}
                    </div>

                    <div className="absolute -bottom-5 inset-x-0 text-center">
                      <span
                        className={`text-[10px] font-mono whitespace-nowrap block truncate ${
                          isSelected ? 'text-primary font-semibold' : 'text-muted-foreground'
                        }`}
                      >
                        {b.label}
                      </span>
                    </div>
                  </div>
                );
              })}
            </div>

            {hoveredBucket && (
              <div className="absolute top-1 right-2 bg-popover border border-border rounded-sm p-2 shadow-lg text-[11px] font-mono tabular-nums z-30 pointer-events-none min-w-40">
                <div className="font-semibold text-foreground border-b border-border pb-1 mb-1">
                  {hoveredBucket.label}
                </div>
                <div className="flex justify-between text-muted-foreground">
                  <span>Total</span>
                  <span className="text-foreground font-semibold">{hoveredBucket.total.toLocaleString()}</span>
                </div>
                {hoveredBucket.error > 0 && (
                  <div className="flex justify-between text-red-400">
                    <span>Errors</span>
                    <span>
                      {hoveredBucket.error.toLocaleString()} (
                      {((hoveredBucket.error / hoveredBucket.total) * 100).toFixed(1)}%)
                    </span>
                  </div>
                )}
              </div>
            )}
          </div>
        </div>
      </CardContent>
    </Card>
  );
};
