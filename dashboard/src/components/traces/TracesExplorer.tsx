import React, { useState, useEffect } from 'react';
import { dbClient } from '../../db/mosaic';
import { queries, TimeRangeFilter } from '../../db/queries';
import { resolveStorageUrls } from '../../db/sources';
import { TraceSummary, TraceSpanRow } from '../../types/telemetry';
import { LatencyHistogram } from './LatencyHistogram';
import { TraceList } from './TraceList';
import { TraceWaterfall } from './TraceWaterfall';
import { SpanDrawer } from './SpanDrawer';
import {
  RefreshCw,
  Filter,
  Search,
  Network,
  CheckCircle2,
  AlertCircle,
  Clock,
  Layers,
  ChevronRight,
} from 'lucide-react';

interface TracesExplorerProps {
  endpoint?: string;
  selectedService: string;
  bucket?: string;
  timeFilter?: TimeRangeFilter;
  refreshTrigger: number;
  onNavigateToLogs?: (traceId: string) => void;
}

export const TracesExplorer: React.FC<TracesExplorerProps> = ({
  endpoint,
  selectedService,
  timeFilter,
  refreshTrigger,
  onNavigateToLogs,
}) => {
  const [traces, setTraces] = useState<TraceSummary[]>([]);
  const [latencyData, setLatencyData] = useState<any[]>([]);
  const [selectedTraceId, setSelectedTraceId] = useState<string | null>(null);
  const [activeSpans, setActiveSpans] = useState<TraceSpanRow[]>([]);
  const [selectedSpan, setSelectedSpan] = useState<TraceSpanRow | null>(null);
  const [resolvedUrls, setResolvedUrls] = useState<string[]>([]);

  // Facet & search filters
  const [statusFilter, setStatusFilter] = useState<'ALL' | 'OK' | 'ERROR'>('ALL');
  const [searchQuery, setSearchQuery] = useState('');
  const [durationPreset, setDurationPreset] = useState<'ALL' | 'fast' | 'medium' | 'slow' | 'critical'>('ALL');
  const [selectedBucketRange, setSelectedBucketRange] = useState<{ minMs: number; maxMs: number; label: string } | null>(null);
  const [isLoading, setIsLoading] = useState(false);

  // Load traces and latency distribution
  const loadTraces = async () => {
    setIsLoading(true);
    try {
      const urls = await resolveStorageUrls('traces', endpoint || '', timeFilter, selectedService);
      setResolvedUrls(urls);
      if (urls.length === 0) {
        setTraces([]);
        setSelectedTraceId(null);
        setActiveSpans([]);
        setLatencyData([]);
        return;
      }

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

      const traceSql = queries.fetchTraceSummaries(
        {
          service: selectedService,
          statusCode: statusFilter,
          search: searchQuery,
          minDurationMs,
          maxDurationMs,
          limit: 100,
        },
        timeFilter,
        urls
      );
      const res = await dbClient.query<TraceSummary>(traceSql);
      setTraces(res.rows);

      // Auto-select first trace if available
      if (res.rows.length > 0 && (!selectedTraceId || !res.rows.some((t) => t.trace_id === selectedTraceId))) {
        setSelectedTraceId(res.rows[0].trace_id);
      } else if (res.rows.length === 0) {
        setSelectedTraceId(null);
        setActiveSpans([]);
      }

      // Fetch latency histogram
      const histSql = queries.fetchLatencyDistribution(selectedService, timeFilter, urls);
      const histRes = await dbClient.query(histSql);
      setLatencyData(histRes.rows);
    } catch (err) {
      console.error('Failed to query traces:', err);
    } finally {
      setIsLoading(false);
    }
  };

  // Load spans whenever selected trace changes
  useEffect(() => {
    if (!selectedTraceId || resolvedUrls.length === 0) {
      setActiveSpans([]);
      return;
    }

    const loadSpans = async () => {
      try {
        const sql = queries.fetchTraceSpans(selectedTraceId, resolvedUrls);
        const res = await dbClient.query<TraceSpanRow>(sql);
        setActiveSpans(res.rows);
        if (res.rows.length > 0) {
          setSelectedSpan(res.rows[0]);
        }
      } catch (err) {
        console.error('Failed to query trace spans:', err);
      }
    };

    loadSpans();
  }, [selectedTraceId, resolvedUrls]);

  useEffect(() => {
    loadTraces();
  }, [endpoint, selectedService, statusFilter, durationPreset, selectedBucketRange, timeFilter, refreshTrigger]);

  const handleSearchSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    loadTraces();
  };

  return (
    <div className="space-y-4">
      {/* Page Title & Trace Search Bar (Datadog & SigNoz style) */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <div className="flex items-center gap-2 text-xs font-mono text-slate-400 mb-0.5">
            <span>Traces</span>
            <span>/</span>
            <span className="text-indigo-400 font-semibold">Distributed Trace Explorer</span>
          </div>
          <h1 className="text-xl font-bold tracking-tight text-white flex items-center gap-2">
            Traces Search & Waterfall
            <span className="text-xs px-2 py-0.5 rounded-full bg-slate-800 text-slate-300 font-mono font-normal">
              {traces.length} Traces Loaded
            </span>
          </h1>
        </div>

        {/* Global Search Form */}
        <form onSubmit={handleSearchSubmit} className="flex items-center gap-2 w-full sm:w-80">
          <div className="relative flex-1">
            <Search className="w-3.5 h-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
            <input
              type="text"
              placeholder="Search trace ID, operation, span..."
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              className="w-full pl-8 pr-3 py-1.5 bg-slate-900 border border-slate-800 rounded-lg text-xs text-slate-200 placeholder-slate-500 focus:outline-none focus:border-indigo-500 font-mono"
            />
          </div>
          <button
            type="submit"
            className="px-3 py-1.5 bg-indigo-600 hover:bg-indigo-500 text-white rounded-lg text-xs font-medium transition"
          >
            Find
          </button>
        </form>
      </div>

      {/* Latency & Distribution Timeline Chart */}
      <LatencyHistogram 
        data={latencyData} 
        selectedBucket={selectedBucketRange?.label}
        onSelectRange={(minMs, maxMs, label) => {
          setSelectedBucketRange({ minMs, maxMs, label });
          setDurationPreset('ALL');
        }}
        onClearRange={() => {
          setSelectedBucketRange(null);
        }}
      />

      {/* Datadog / SigNoz Facet Filters Toolbar */}
      <div className="flex flex-wrap items-center justify-between bg-slate-900/80 p-3 rounded-xl border border-slate-800/80 gap-3 text-xs">
        <div className="flex flex-wrap items-center gap-3">
          {/* Status Code Facet */}
          <div className="flex items-center gap-1.5">
            <span className="text-slate-400 font-medium">Status:</span>
            {(['ALL', 'OK', 'ERROR'] as const).map((code) => (
              <button
                key={code}
                onClick={() => setStatusFilter(code)}
                className={`px-2 py-1 rounded text-[11px] font-medium transition ${
                  statusFilter === code
                    ? 'bg-indigo-600 text-white shadow-sm'
                    : 'bg-slate-800 text-slate-400 hover:text-slate-200'
                }`}
              >
                {code}
              </button>
            ))}
          </div>

          <div className="h-4 w-[1px] bg-slate-800 hidden sm:block" />

          {/* Duration Range Facet */}
          <div className="flex items-center gap-1.5">
            <span className="text-slate-400 font-medium">Duration:</span>
            {[
              { id: 'ALL' as const, label: 'All' },
              { id: 'fast' as const, label: '< 50ms' },
              { id: 'medium' as const, label: '50-500ms' },
              { id: 'slow' as const, label: '500ms-2s' },
              { id: 'critical' as const, label: '> 5s (Incident)' },
            ].map((d) => (
              <button
                key={d.id}
                onClick={() => {
                  setDurationPreset(d.id);
                  setSelectedBucketRange(null);
                }}
                className={`px-2 py-1 rounded text-[11px] font-medium transition ${
                  durationPreset === d.id
                    ? d.id === 'critical'
                      ? 'bg-rose-600 text-white shadow-sm font-bold'
                      : 'bg-indigo-600 text-white shadow-sm'
                    : d.id === 'critical'
                    ? 'bg-rose-950/40 text-rose-300 border border-rose-500/30 hover:bg-rose-900/50'
                    : 'bg-slate-800 text-slate-400 hover:text-slate-200'
                }`}
              >
                {d.label}
              </button>
            ))}
          </div>
        </div>

        <button
          onClick={loadTraces}
          disabled={isLoading}
          className="flex items-center gap-1.5 px-3 py-1 bg-slate-800 hover:bg-slate-700 text-slate-300 rounded-lg text-xs transition disabled:opacity-50"
        >
          <RefreshCw className={`w-3.5 h-3.5 ${isLoading ? 'animate-spin' : ''}`} />
          Refresh Traces
        </button>
      </div>

      {/* Main 2-Column Observability Layout (Trace List on Left / Waterfall on Right) */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
        {/* Left Column: Trace List (5 cols) */}
        <div className="lg:col-span-5">
          <TraceList
            traces={traces}
            selectedTraceId={selectedTraceId}
            onSelectTrace={setSelectedTraceId}
            isLoading={isLoading}
          />
        </div>

        {/* Right Column: Execution Waterfall Tree (7 cols) */}
        <div className="lg:col-span-7">
          <TraceWaterfall
            spans={activeSpans}
            onSelectSpan={setSelectedSpan}
            selectedSpanId={selectedSpan?.span_id || null}
          />
        </div>
      </div>

      {/* Span Attributes Drawer / Inspector Modal */}
      {selectedSpan && (
        <SpanDrawer
          span={selectedSpan}
          onClose={() => setSelectedSpan(null)}
          onNavigateToLogs={onNavigateToLogs}
        />
      )}
    </div>
  );
};
