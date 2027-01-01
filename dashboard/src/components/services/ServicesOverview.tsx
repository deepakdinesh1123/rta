import React, { useState, useEffect } from 'react';
import { runTraces, tableToObjects, timeFilterToTimeRange, TimeRangeFilter } from '@/db/queryClient';
import { ArrowRight, Search } from 'lucide-react';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';

interface ServiceRED {
  service_name: string;
  total_spans: number;
  error_spans: number;
  error_rate_pct: number;
  avg_duration_ms: number;
  p50_ms: number;
  p95_ms: number;
  p99_ms: number;
  max_duration_ms?: number;
}

interface ServicesOverviewProps {
  endpoint?: string;
  bucket?: string;
  timeFilter?: TimeRangeFilter;
  onNavigateToTraces: (service: string) => void;
  onNavigateToMetrics: (service: string) => void;
  refreshTrigger: number;
}

function formatDuration(ms: number): string {
  if (!Number.isFinite(ms)) return '—';
  if (ms >= 1000) return `${(ms / 1000).toFixed(2)} s`;
  return `${ms.toFixed(1)} ms`;
}

export const ServicesOverview: React.FC<ServicesOverviewProps> = ({
  endpoint,
  timeFilter,
  onNavigateToTraces,
  onNavigateToMetrics,
  refreshTrigger,
}) => {
  const [services, setServices] = useState<ServiceRED[]>([]);
  const [searchTerm, setSearchTerm] = useState('');
  const [isLoading, setIsLoading] = useState(true);

  const loadServicesRED = async () => {
    setIsLoading(true);
    try {
      const time_range = timeFilterToTimeRange(timeFilter);
      const table = await runTraces({
        time_range,
        aggregate_by: 'services',
      });
      setServices(tableToObjects<ServiceRED>(table));
    } catch (err) {
      console.error('Failed to load services RED metrics:', err);
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    loadServicesRED();
  }, [endpoint, refreshTrigger, timeFilter]);

  const filteredServices = services.filter((s) =>
    s.service_name.toLowerCase().includes(searchTerm.toLowerCase())
  );

  const totalSpans = services.reduce((acc, s) => acc + Number(s.total_spans || 0), 0);
  const totalErrors = services.reduce((acc, s) => acc + Number(s.error_spans || 0), 0);
  const globalErrorRate = totalSpans > 0 ? (totalErrors / totalSpans) * 100 : 0;
  const maxSpans = Math.max(...services.map((s) => Number(s.total_spans || 0)), 1);

  return (
    <div className="space-y-4">
      {/* Page Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <h1 className="text-base font-semibold tracking-tight text-foreground">Services</h1>
          <Badge variant="secondary" className="tabular-nums">
            {services.length}
          </Badge>
        </div>

        <div className="relative w-full sm:w-64">
          <Search className="h-3.5 w-3.5 text-muted-foreground absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
          <Input
            type="text"
            placeholder="Filter services..."
            value={searchTerm}
            onChange={(e) => setSearchTerm(e.target.value)}
            className="pl-8 h-7"
          />
        </div>
      </div>

      {/* RED Summary Strip */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        <Card>
          <CardContent className="p-3">
            <div className="text-[11px] text-muted-foreground">Active Services</div>
            <div className="mt-1 text-xl font-semibold font-mono tabular-nums text-foreground">
              {services.length}
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardContent className="p-3">
            <div className="text-[11px] text-muted-foreground">Total Spans</div>
            <div className="mt-1 text-xl font-semibold font-mono tabular-nums text-foreground">
              {totalSpans.toLocaleString()}
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardContent className="p-3">
            <div className="text-[11px] text-muted-foreground">Error Rate</div>
            <div className="mt-1 flex items-baseline gap-2">
              <span
                className={`text-xl font-semibold font-mono tabular-nums ${
                  globalErrorRate > 0 ? 'text-red-400' : 'text-emerald-400'
                }`}
              >
                {globalErrorRate.toFixed(2)}%
              </span>
              <span className="text-[11px] font-mono tabular-nums text-muted-foreground">
                ({totalErrors.toLocaleString()} err)
              </span>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardContent className="p-3">
            <div className="text-[11px] text-muted-foreground">Top Service P95</div>
            <div className="mt-1 text-xl font-semibold font-mono tabular-nums text-foreground">
              {services.length > 0 ? formatDuration(Number(services[0].p95_ms)) : '—'}
            </div>
          </CardContent>
        </Card>
      </div>

      {/* Services RED Table */}
      <Card>
        <CardHeader>
          <CardTitle>Service RED Metrics</CardTitle>
          <span className="text-[11px] font-mono text-muted-foreground">
            Rate · Errors · Duration
          </span>
        </CardHeader>

        {isLoading ? (
          <div className="p-10 text-center text-xs text-muted-foreground font-mono">
            Loading service metrics...
          </div>
        ) : filteredServices.length === 0 ? (
          <div className="p-10 text-center text-xs text-muted-foreground">
            {searchTerm ? `No services matching "${searchTerm}".` : 'No services recorded in this time window.'}
          </div>
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>Service</TableHead>
                <TableHead>Spans</TableHead>
                <TableHead className="text-right">Error Rate</TableHead>
                <TableHead className="text-right">Avg</TableHead>
                <TableHead className="text-right">P50</TableHead>
                <TableHead className="text-right">P95</TableHead>
                <TableHead className="text-right">P99</TableHead>
                <TableHead className="text-right">Max</TableHead>
                <TableHead className="text-right">Inspect</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody className="font-mono tabular-nums">
              {filteredServices.map((svc) => {
                const spanSharePct = Math.max(2, (Number(svc.total_spans) / maxSpans) * 100);
                const errRate = Number(svc.error_rate_pct || 0);

                return (
                  <TableRow key={svc.service_name}>
                    <TableCell className="font-sans font-medium text-foreground">
                      <button
                        onClick={() => onNavigateToTraces(svc.service_name)}
                        className="hover:text-primary transition-colors text-left cursor-pointer"
                      >
                        {svc.service_name}
                      </button>
                    </TableCell>
                    <TableCell>
                      <div className="flex items-center gap-2.5">
                        <span className="w-16 text-foreground">
                          {Number(svc.total_spans).toLocaleString()}
                        </span>
                        <div className="w-20 h-1.5 rounded-sm bg-secondary overflow-hidden hidden sm:block">
                          <div
                            className="h-full bg-primary/80"
                            style={{ width: `${spanSharePct}%` }}
                          />
                        </div>
                      </div>
                    </TableCell>
                    <TableCell className="text-right">
                      <Badge variant={errRate > 0 ? 'destructive' : 'success'}>
                        {errRate.toFixed(2)}%
                      </Badge>
                    </TableCell>
                    <TableCell className="text-right text-muted-foreground">
                      {formatDuration(Number(svc.avg_duration_ms))}
                    </TableCell>
                    <TableCell className="text-right text-muted-foreground">
                      {formatDuration(Number(svc.p50_ms))}
                    </TableCell>
                    <TableCell className="text-right text-foreground">
                      {formatDuration(Number(svc.p95_ms))}
                    </TableCell>
                    <TableCell className="text-right text-amber-400">
                      {formatDuration(Number(svc.p99_ms))}
                    </TableCell>
                    <TableCell className="text-right text-muted-foreground">
                      {formatDuration(Number(svc.max_duration_ms || 0))}
                    </TableCell>
                    <TableCell className="text-right font-sans">
                      <div className="inline-flex items-center gap-1">
                        <Button
                          variant="ghost"
                          size="xs"
                          onClick={() => onNavigateToTraces(svc.service_name)}
                        >
                          Traces
                          <ArrowRight className="h-3 w-3" />
                        </Button>
                        <Button
                          variant="ghost"
                          size="xs"
                          onClick={() => onNavigateToMetrics(svc.service_name)}
                        >
                          Metrics
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        )}
      </Card>
    </div>
  );
};
