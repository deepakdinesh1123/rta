import React, { useState, useEffect } from 'react';
import { runTraces, tableToObjects, timeFilterToTimeRange, TimeRangeFilter } from '@/db/queryClient';
import { TraceSummary, TraceSpanRow } from '@/types/telemetry';
import { LatencyHistogram } from './LatencyHistogram';
import { TraceList } from './TraceList';
import { TraceWaterfall } from './TraceWaterfall';
import { SpanDrawer } from './SpanDrawer';
import { RefreshCw, Search } from 'lucide-react';
import { Input } from '@/components/ui/input';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Separator } from '@/components/ui/separator';

interface TracesExplorerProps {
  endpoint?: string;
  selectedService: string;
  bucket?: string;
  timeFilter?: TimeRangeFilter;
  refreshTrigger: number;
  initialTraceId?: string | null;
  onNavigateToLogs?: (traceId: string) => void;
}

export const TracesExplorer: React.FC<TracesExplorerProps> = ({
  endpoint,
  selectedService,
  timeFilter,
  refreshTrigger,
  initialTraceId,
  onNavigateToLogs,
}) => {
  const [traces, setTraces] = useState<TraceSummary[]>([]);
  const [latencyData, setLatencyData] = useState<any[]>([]);
  const [selectedTraceId, setSelectedTraceId] = useState<string | null>(initialTraceId || null);
  const [activeSpans, setActiveSpans] = useState<TraceSpanRow[]>([]);
  const [selectedSpan, setSelectedSpan] = useState<TraceSpanRow | null>(null);

  const [statusFilter, setStatusFilter] = useState<'ALL' | 'OK' | 'ERROR'>('ALL');
  const [searchQuery, setSearchQuery] = useState('');
  const [durationPreset, setDurationPreset] = useState<'ALL' | 'fast' | 'medium' | 'slow' | 'critical'>('ALL');
  const [selectedBucketRange, setSelectedBucketRange] = useState<{ minMs: number; maxMs: number; label: string } | null>(null);
  const [isLoading, setIsLoading] = useState(false);

  useEffect(() => {
    if (initialTraceId) {
      setSelectedTraceId(initialTraceId);
    }
  }, [initialTraceId]);

  const loadTraces = async () => {
    setIsLoading(true);
    try {
      const timeRange = timeFilterToTimeRange(timeFilter);
      const services = selectedService && selectedService !== 'ALL' ? [selectedService] : undefined;

      let minDurationMs: number | undefined;
      let maxDurationMs: number | undefined;

      if (selectedBucketRange) {
        minDurationMs = selectedBucketRange.minMs;
        maxDurationMs = selectedBucketRange.maxMs;
      } else if (durationPreset === 'fast') {
        maxDurationMs = 50.0;
      } else if (durationPreset === 'medium') {
        minDurationMs = 50.0;
        maxDurationMs = 500.0;
      } else if (durationPreset === 'slow') {
        minDurationMs = 500.0;
        maxDurationMs = 2000.0;
      } else if (durationPreset === 'critical') {
        minDurationMs = 5000.0;
      }

      const statusCode = statusFilter !== 'ALL' ? statusFilter : undefined;
      const minDurationNano = minDurationMs !== undefined ? Math.round(minDurationMs * 1_000_000) : undefined;
      const maxDurationNano = maxDurationMs !== undefined ? Math.round(maxDurationMs * 1_000_000) : undefined;

      const [traceTable, histTable] = await Promise.all([
        runTraces({
          time_range: timeRange,
          services,
          status_code: statusCode,
          search_query: searchQuery.trim() || undefined,
          min_duration_nano: minDurationNano,
          max_duration_nano: maxDurationNano,
          limit: 100,
        }),
        runTraces({
          time_range: timeRange,
          services,
          aggregate_by: 'latency',
        }),
      ]);

      const traceRows = tableToObjects<TraceSummary>(traceTable);
      setTraces(traceRows);
      setLatencyData(tableToObjects(histTable));

      if (traceRows.length > 0 && (!selectedTraceId || !traceRows.some((t) => t.trace_id === selectedTraceId))) {
        if (!initialTraceId) {
          setSelectedTraceId(traceRows[0].trace_id);
        }
      } else if (traceRows.length === 0 && !initialTraceId) {
        setSelectedTraceId(null);
        setActiveSpans([]);
      }
    } catch (err) {
      console.error('Failed to query traces:', err);
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    if (!selectedTraceId) {
      setActiveSpans([]);
      return;
    }

    const loadSpans = async () => {
      try {
        const timeRange = timeFilterToTimeRange(timeFilter);
        const spansTable = await runTraces({
          time_range: timeRange,
          trace_id: selectedTraceId,
        });
        setActiveSpans(tableToObjects<TraceSpanRow>(spansTable));
      } catch (err) {
        console.error('Failed to query trace spans:', err);
      }
    };

    loadSpans();
  }, [selectedTraceId, timeFilter]);

  useEffect(() => {
    loadTraces();
  }, [endpoint, selectedService, statusFilter, durationPreset, selectedBucketRange, timeFilter, refreshTrigger]);

  const handleSearchSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    loadTraces();
  };

  return (
    <div className="space-y-4">
      {/* Header & Search */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <h1 className="text-base font-semibold tracking-tight text-foreground">Traces</h1>
          <Badge variant="secondary" className="tabular-nums">
            {traces.length}
          </Badge>
        </div>

        <form onSubmit={handleSearchSubmit} className="flex items-center gap-2 w-full sm:w-80">
          <div className="relative flex-1">
            <Search className="h-3.5 w-3.5 text-muted-foreground absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
            <Input
              type="text"
              placeholder="Search trace ID, operation, service..."
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              className="pl-8 h-7 font-mono"
            />
          </div>
          <Button type="submit" size="sm">
            Search
          </Button>
        </form>
      </div>

      {/* Server-Driven Latency Histogram */}
      <LatencyHistogram
        data={latencyData}
        selectedBucket={selectedBucketRange?.label}
        onSelectRange={(minMs, maxMs, label) => {
          setSelectedBucketRange({ minMs, maxMs, label });
          setDurationPreset('ALL');
        }}
        onClearRange={() => setSelectedBucketRange(null)}
      />

      {/* Filter Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-border bg-card px-3 py-2 text-xs">
        <div className="flex flex-wrap items-center gap-3">
          <div className="flex items-center gap-2">
            <span className="text-[11px] text-muted-foreground">Status</span>
            <Tabs value={statusFilter} onValueChange={(v) => setStatusFilter(v as 'ALL' | 'OK' | 'ERROR')}>
              <TabsList>
                <TabsTrigger value="ALL">All</TabsTrigger>
                <TabsTrigger value="OK">OK</TabsTrigger>
                <TabsTrigger value="ERROR">Error</TabsTrigger>
              </TabsList>
            </Tabs>
          </div>

          <Separator orientation="vertical" className="h-4 hidden sm:block" />

          <div className="flex items-center gap-2">
            <span className="text-[11px] text-muted-foreground">Duration</span>
            <Tabs
              value={durationPreset}
              onValueChange={(v) => {
                setDurationPreset(v as any);
                setSelectedBucketRange(null);
              }}
            >
              <TabsList>
                <TabsTrigger value="ALL">All</TabsTrigger>
                <TabsTrigger value="fast">&lt;50ms</TabsTrigger>
                <TabsTrigger value="medium">50–500ms</TabsTrigger>
                <TabsTrigger value="slow">500ms–2s</TabsTrigger>
                <TabsTrigger value="critical">&gt;5s</TabsTrigger>
              </TabsList>
            </Tabs>
          </div>
        </div>

        <Button variant="outline" size="sm" onClick={loadTraces} disabled={isLoading}>
          <RefreshCw className={`h-3.5 w-3.5 ${isLoading ? 'animate-spin' : ''}`} />
          Refresh
        </Button>
      </div>

      {/* 2-Column Split: Trace List + Waterfall */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-start">
        <div className="lg:col-span-5">
          <TraceList
            traces={traces}
            selectedTraceId={selectedTraceId}
            onSelectTrace={setSelectedTraceId}
            isLoading={isLoading}
          />
        </div>

        <div className="lg:col-span-7">
          <TraceWaterfall
            spans={activeSpans}
            onSelectSpan={setSelectedSpan}
            selectedSpanId={selectedSpan?.span_id || null}
          />
        </div>
      </div>

      <SpanDrawer
        span={selectedSpan}
        onClose={() => setSelectedSpan(null)}
        onNavigateToLogs={onNavigateToLogs}
      />
    </div>
  );
};
