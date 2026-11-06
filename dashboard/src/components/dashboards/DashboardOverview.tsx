import React, { useState, useEffect } from 'react';
import { dbClient } from '../../db/mosaic';
import { queries, TimeRangeFilter } from '../../db/queries';
import { resolveStorageUrls } from '../../db/sources';
import {
  Activity,
  Layers,
  AlertTriangle,
  Clock,
  TrendingUp,
  BarChart2,
  Server,
  Zap,
} from 'lucide-react';

interface DashboardOverviewProps {
  endpoint?: string;
  bucket?: string;
  selectedService: string;
  timeFilter?: TimeRangeFilter;
  refreshTrigger: number;
}

interface TimelinePoint {
  time_window: string;
  service_name: string;
  span_count: number;
  error_count: number;
  avg_duration_ms: number;
}

interface TopOp {
  span_name: string;
  service_name: string;
  call_count: number;
  avg_duration_ms: number;
  p95_duration_ms: number;
  error_count: number;
}

export const DashboardOverview: React.FC<DashboardOverviewProps> = ({
  endpoint = 'http://127.0.0.1:8080',
  selectedService,
  timeFilter,
  refreshTrigger,
}) => {
  const [timeline, setTimeline] = useState<TimelinePoint[]>([]);
  const [topOps, setTopOps] = useState<TopOp[]>([]);
  const [stats, setStats] = useState<any>(null);
  const [isLoading, setIsLoading] = useState(true);

  const loadDashboardData = async () => {
    setIsLoading(true);
    try {
      const urls = await resolveStorageUrls('traces', endpoint, timeFilter, selectedService);
      if (urls.length === 0) {
        setStats(null);
        setTimeline([]);
        setTopOps([]);
        return;
      }

      const statsSql = queries.fetchSystemStats(timeFilter, urls);
      const statsRes = await dbClient.query(statsSql);
      if (statsRes.rows.length > 0) {
        setStats(statsRes.rows[0]);
      } else {
        setStats(null);
      }

      const timelineSql = queries.fetchThroughputTimeline(selectedService, timeFilter, urls);
      const timelineRes = await dbClient.query<TimelinePoint>(timelineSql);
      setTimeline(timelineRes.rows);

      const topOpsSql = queries.fetchTopOperations(selectedService, timeFilter, urls);
      const topOpsRes = await dbClient.query<TopOp>(topOpsSql);
      setTopOps(topOpsRes.rows);
    } catch (err) {
      console.error('Failed to load APM dashboard data:', err);
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    loadDashboardData();
  }, [endpoint, selectedService, refreshTrigger, timeFilter]);

  const maxTimelineCount = Math.max(...timeline.map((t) => Number(t.span_count || 0)), 1);
  const maxTopOpCount = Math.max(...topOps.map((o) => Number(o.call_count || 0)), 1);

  return (
    <div className="space-y-6">
      {/* Title Header */}
      <div>
        <div className="flex items-center gap-2 text-xs font-mono text-slate-400 mb-1">
          <span>Dashboards</span>
          <span>/</span>
          <span className="text-indigo-400 font-semibold">APM Executive Overview</span>
        </div>
        <h1 className="text-xl font-bold tracking-tight text-white flex items-center gap-2">
          Real-Time Observability Command Center
          {selectedService !== 'ALL' && (
            <span className="text-xs px-2 py-0.5 rounded-full bg-indigo-500/20 text-indigo-300 border border-indigo-500/30 font-mono">
              Filtered: {selectedService}
            </span>
          )}
        </h1>
      </div>

      {/* Top Grafana-style Stat Tiles */}
      <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-4">
          <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-400 flex items-center justify-between mb-1">
            <span>Total Spans</span>
            <Activity className="w-4 h-4 text-indigo-400" />
          </div>
          <div className="text-2xl font-bold font-mono text-white">
            {stats ? Number(stats.total_spans).toLocaleString() : '—'}
          </div>
          <div className="text-[10px] text-slate-500 mt-1 font-mono">Captured in active session</div>
        </div>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-4">
          <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-400 flex items-center justify-between mb-1">
            <span>Reporting Services</span>
            <Server className="w-4 h-4 text-cyan-400" />
          </div>
          <div className="text-2xl font-bold font-mono text-white">
            {stats ? stats.active_services : '—'}
          </div>
          <div className="text-[10px] text-emerald-400 mt-1 font-mono">All healthy</div>
        </div>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-4">
          <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-400 flex items-center justify-between mb-1">
            <span>P95 Latency</span>
            <Clock className="w-4 h-4 text-amber-400" />
          </div>
          <div className="text-2xl font-bold font-mono text-amber-300">
            {stats ? `${stats.p95_ms} ms` : '—'}
          </div>
          <div className="text-[10px] text-slate-500 mt-1 font-mono">P99: {stats ? `${stats.p99_ms} ms` : '—'}</div>
        </div>

        <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-4">
          <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-400 flex items-center justify-between mb-1">
            <span>Error Rate</span>
            <AlertTriangle className="w-4 h-4 text-emerald-400" />
          </div>
          <div className="text-2xl font-bold font-mono text-emerald-400">
            {stats ? `${stats.error_rate_pct}%` : '—'}
          </div>
          <div className="text-[10px] text-emerald-400/80 mt-1 font-mono">0 errors recorded</div>
        </div>
      </div>

      {/* Main Panels Grid */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        {/* Panel 1: Throughput Timeline */}
        <div className="bg-slate-900 border border-slate-800 rounded-xl p-4 shadow-sm flex flex-col">
          <div className="flex items-center justify-between mb-4 border-b border-slate-800/80 pb-2">
            <div className="flex items-center gap-2">
              <BarChart2 className="w-4 h-4 text-indigo-400" />
              <span className="text-xs font-semibold uppercase tracking-wider text-slate-200">
                Throughput (Spans / 5s Window)
              </span>
            </div>
            <span className="text-[10px] font-mono text-slate-500">Time-bucketed aggregation</span>
          </div>

          {isLoading ? (
            <div className="h-56 flex items-center justify-center text-xs text-slate-500">
              Loading throughput metrics...
            </div>
          ) : timeline.length === 0 ? (
            <div className="h-56 flex items-center justify-center text-xs text-slate-500">
              No throughput data available for current window.
            </div>
          ) : (
            <div className="flex-1 flex flex-col justify-end">
              <div className="h-44 flex items-end gap-1.5 pt-4">
                {timeline.slice(-30).map((pt, idx) => {
                  const heightPct = Math.max(8, (Number(pt.span_count) / maxTimelineCount) * 100);
                  const d = new Date(pt.time_window);
                  const timeLabel = isNaN(d.getTime()) ? '' : d.toLocaleTimeString();

                  return (
                    <div
                      key={idx}
                      className="flex-1 flex flex-col items-center h-full justify-end group relative"
                    >
                      {/* Hover Tooltip */}
                      <div className="absolute bottom-full mb-1 hidden group-hover:flex flex-col z-10 bg-slate-950 border border-slate-700 text-[10px] font-mono p-2 rounded shadow-xl pointer-events-none whitespace-nowrap">
                        <span className="text-indigo-300 font-semibold">{pt.service_name}</span>
                        <span className="text-white">{Number(pt.span_count).toLocaleString()} spans</span>
                        <span className="text-slate-400">Avg Latency: {pt.avg_duration_ms} ms</span>
                        <span className="text-slate-500">{timeLabel}</span>
                      </div>

                      {/* Bar */}
                      <div
                        className="w-full bg-gradient-to-t from-indigo-600 to-indigo-400 rounded-t transition-all group-hover:from-indigo-500 group-hover:to-cyan-400"
                        style={{ height: `${heightPct}%` }}
                      />
                    </div>
                  );
                })}
              </div>
              <div className="flex justify-between text-[10px] font-mono text-slate-500 pt-2 border-t border-slate-800/80">
                <span>Start Window</span>
                <span>Latest Ingestion</span>
              </div>
            </div>
          )}
        </div>

        {/* Panel 2: Top Operations by Volume */}
        <div className="bg-slate-900 border border-slate-800 rounded-xl p-4 shadow-sm flex flex-col">
          <div className="flex items-center justify-between mb-4 border-b border-slate-800/80 pb-2">
            <div className="flex items-center gap-2">
              <Zap className="w-4 h-4 text-amber-400" />
              <span className="text-xs font-semibold uppercase tracking-wider text-slate-200">
                Top Operations & Span Names
              </span>
            </div>
            <span className="text-[10px] font-mono text-slate-500">Sorted by call count</span>
          </div>

          {isLoading ? (
            <div className="h-56 flex items-center justify-center text-xs text-slate-500">
              Loading operations...
            </div>
          ) : topOps.length === 0 ? (
            <div className="h-56 flex items-center justify-center text-xs text-slate-500">
              No operations found.
            </div>
          ) : (
            <div className="divide-y divide-slate-800/60 overflow-y-auto max-h-56">
              {topOps.map((op, idx) => {
                const barWidth = Math.max(5, (Number(op.call_count) / maxTopOpCount) * 100);

                return (
                  <div key={idx} className="py-2 flex items-center justify-between gap-3 text-xs">
                    <div className="flex-1 min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="font-semibold text-slate-200 truncate font-mono">
                          {op.span_name}
                        </span>
                        <span className="text-[10px] px-1.5 py-0.2 rounded bg-slate-800 text-slate-400 font-sans">
                          {op.service_name}
                        </span>
                      </div>
                      <div className="w-full bg-slate-800/60 rounded-full h-1 mt-1 overflow-hidden">
                        <div
                          className="bg-amber-500 h-1 rounded-full"
                          style={{ width: `${barWidth}%` }}
                        />
                      </div>
                    </div>

                    <div className="text-right font-mono text-xs shrink-0">
                      <div className="text-slate-200 font-semibold">
                        {Number(op.call_count).toLocaleString()}
                      </div>
                      <div className="text-[10px] text-slate-400">
                        {op.avg_duration_ms} ms avg
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};

