import React, { useState, useEffect } from 'react';
import { runTraces, tableToObjects, timeFilterToTimeRange, TimeRangeFilter } from '@/db/queryClient';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';

interface DashboardOverviewProps {
  endpoint?: string;
  bucket?: string;
  selectedService: string;
  timeFilter?: TimeRangeFilter;
  refreshTrigger: number;
}

interface TimelinePoint {
  timestamp_ms: number;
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
  endpoint,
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
      const time_range = timeFilterToTimeRange(timeFilter);
      const services = selectedService && selectedService !== 'ALL' ? [selectedService] : undefined;

      const [statsTable, timelineTable, topOpsTable] = await Promise.all([
        runTraces({ time_range, services, aggregate_by: 'summary' }),
        runTraces({ time_range, services, aggregate_by: 'throughput' }),
        runTraces({ time_range, services, aggregate_by: 'operations' }),
      ]);

      const statsRows = tableToObjects(statsTable);
      setStats(statsRows.length > 0 ? statsRows[0] : null);
      setTimeline(tableToObjects<TimelinePoint>(timelineTable));
      setTopOps(tableToObjects<TopOp>(topOpsTable));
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
  const errorRate = Number(stats?.error_rate_pct || 0);

  return (
    <div className="space-y-4">
      {/* Header */}
      <div className="flex items-center gap-2.5">
        <h1 className="text-base font-semibold tracking-tight text-foreground">APM Overview</h1>
        {selectedService !== 'ALL' && <Badge variant="default">{selectedService}</Badge>}
      </div>

      {/* Summary KPI Row */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        <Card>
          <CardContent className="p-3">
            <div className="text-[11px] text-muted-foreground">Total Spans</div>
            <div className="mt-1 text-xl font-semibold font-mono tabular-nums text-foreground">
              {stats ? Number(stats.total_spans).toLocaleString() : '—'}
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardContent className="p-3">
            <div className="text-[11px] text-muted-foreground">Reporting Services</div>
            <div className="mt-1 text-xl font-semibold font-mono tabular-nums text-foreground">
              {stats ? stats.active_services : '—'}
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardContent className="p-3">
            <div className="text-[11px] text-muted-foreground">P95 / P99 Latency</div>
            <div className="mt-1 flex items-baseline gap-2 font-mono tabular-nums">
              <span className="text-xl font-semibold text-foreground">
                {stats ? `${stats.p95_ms} ms` : '—'}
              </span>
              <span className="text-[11px] text-muted-foreground">
                P99: {stats ? `${stats.p99_ms} ms` : '—'}
              </span>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardContent className="p-3">
            <div className="text-[11px] text-muted-foreground">Error Rate</div>
            <div className="mt-1 flex items-baseline gap-2 font-mono tabular-nums">
              <span
                className={`text-xl font-semibold ${
                  errorRate > 0 ? 'text-red-400' : 'text-emerald-400'
                }`}
              >
                {stats ? `${errorRate.toFixed(2)}%` : '—'}
              </span>
              <span className="text-[11px] text-muted-foreground">
                ({stats ? Number(stats.error_spans || 0).toLocaleString() : '0'} err)
              </span>
            </div>
          </CardContent>
        </Card>
      </div>

      {/* Grafana-style 2-Column Panel Grid */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        {/* Panel 1: Throughput Timeline */}
        <Card className="flex flex-col">
          <CardHeader>
            <CardTitle>Throughput Timeline</CardTitle>
            <span className="text-[11px] font-mono text-muted-foreground">Spans per bucket</span>
          </CardHeader>
          <CardContent className="flex-1 flex flex-col justify-end">
            {isLoading ? (
              <div className="h-52 flex items-center justify-center text-xs font-mono text-muted-foreground">
                Loading throughput...
              </div>
            ) : timeline.length === 0 ? (
              <div className="h-52 flex items-center justify-center text-xs text-muted-foreground">
                No throughput data in this window.
              </div>
            ) : (
              <div>
                <div className="h-44 flex items-end gap-1 pt-2 border-b border-border pb-1">
                  {timeline.slice(-40).map((pt, idx) => {
                    const heightPct = Math.max(4, (Number(pt.span_count) / maxTimelineCount) * 100);
                    const hasErr = Number(pt.error_count) > 0;
                    const d = new Date(Number(pt.timestamp_ms));
                    const timeLabel = isNaN(d.getTime()) ? '' : d.toLocaleTimeString();

                    return (
                      <div
                        key={idx}
                        className="flex-1 flex flex-col items-center h-full justify-end group relative"
                      >
                        <div className="absolute bottom-full mb-1.5 hidden group-hover:flex flex-col z-20 bg-popover border border-border text-[11px] font-mono p-2 rounded-sm shadow-lg pointer-events-none whitespace-nowrap">
                          <span className="text-foreground font-semibold">{pt.service_name}</span>
                          <span className="text-muted-foreground">
                            {Number(pt.span_count).toLocaleString()} spans ({pt.error_count} err)
                          </span>
                          <span className="text-muted-foreground">Avg: {pt.avg_duration_ms} ms</span>
                          <span className="text-muted-foreground/70">{timeLabel}</span>
                        </div>

                        <div
                          className={`w-full rounded-t-[2px] transition-colors ${
                            hasErr
                              ? 'bg-red-500/80 group-hover:bg-red-400'
                              : 'bg-primary/75 group-hover:bg-primary'
                          }`}
                          style={{ height: `${heightPct}%` }}
                        />
                      </div>
                    );
                  })}
                </div>
                <div className="flex justify-between text-[10px] font-mono text-muted-foreground pt-1.5">
                  <span>
                    {timeline.length > 0
                      ? new Date(Number(timeline[Math.max(0, timeline.length - 40)].timestamp_ms)).toLocaleTimeString()
                      : ''}
                  </span>
                  <span>
                    {timeline.length > 0
                      ? new Date(Number(timeline[timeline.length - 1].timestamp_ms)).toLocaleTimeString()
                      : ''}
                  </span>
                </div>
              </div>
            )}
          </CardContent>
        </Card>

        {/* Panel 2: Top Operations */}
        <Card className="flex flex-col">
          <CardHeader>
            <CardTitle>Top Operations</CardTitle>
            <span className="text-[11px] font-mono text-muted-foreground">Sorted by max latency</span>
          </CardHeader>
          {isLoading ? (
            <div className="h-56 flex items-center justify-center text-xs font-mono text-muted-foreground">
              Loading operations...
            </div>
          ) : topOps.length === 0 ? (
            <div className="h-56 flex items-center justify-center text-xs text-muted-foreground">
              No operations found.
            </div>
          ) : (
            <div className="max-h-60 overflow-y-auto">
              <Table>
                <TableHeader>
                  <TableRow className="hover:bg-transparent">
                    <TableHead>Operation</TableHead>
                    <TableHead>Service</TableHead>
                    <TableHead className="text-right">Calls</TableHead>
                    <TableHead className="text-right">P95</TableHead>
                    <TableHead className="text-right">Errors</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody className="font-mono tabular-nums">
                  {topOps.map((op, idx) => (
                    <TableRow key={idx}>
                      <TableCell className="text-foreground max-w-[200px] truncate" title={op.span_name}>
                        {op.span_name}
                      </TableCell>
                      <TableCell className="text-muted-foreground font-sans">{op.service_name}</TableCell>
                      <TableCell className="text-right text-foreground">
                        {Number(op.call_count).toLocaleString()}
                      </TableCell>
                      <TableCell className="text-right text-muted-foreground">
                        {op.p95_duration_ms} ms
                      </TableCell>
                      <TableCell className="text-right">
                        <span className={Number(op.error_count) > 0 ? 'text-red-400' : 'text-muted-foreground'}>
                          {Number(op.error_count).toLocaleString()}
                        </span>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </Card>
      </div>
    </div>
  );
};
