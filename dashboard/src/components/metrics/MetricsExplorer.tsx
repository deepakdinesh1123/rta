import React, { useState, useEffect, useRef } from 'react';
import { runMetrics, tableToObjects, timeFilterToTimeRange, TimeRangeFilter } from '@/db/queryClient';
import { MetricsDisplayConfig } from '@/db/sources';
import { MetricTimeSeries, formatMetricValue } from './MetricTimeSeries';
import { RefreshCw, Search, ChevronDown, Check, X } from 'lucide-react';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';

interface MetricsExplorerProps {
  endpoint?: string;
  services: string[];
  selectedService: string;
  onServiceChange: (service: string) => void;
  bucket?: string;
  timeFilter?: TimeRangeFilter;
  refreshTrigger: number;
  metricsConfig?: MetricsDisplayConfig;
}

interface MetricMeta {
  metric_name: string;
  metric_type: string;
  metric_unit: string;
}

type AggregationFn = 'avg' | 'sum' | 'min' | 'max' | 'count';

export const MetricsExplorer: React.FC<MetricsExplorerProps> = ({
  endpoint,
  services,
  selectedService,
  onServiceChange,
  timeFilter,
  refreshTrigger,
  metricsConfig,
}) => {
  const [metricList, setMetricList] = useState<MetricMeta[]>([]);
  const [selectedMetric, setSelectedMetric] = useState<string>('');
  const [aggregation, setAggregation] = useState<AggregationFn>('avg');
  const [seriesData, setSeriesData] = useState<any[]>([]);
  const [searchTerm, setSearchTerm] = useState('');
  const [metricPickerOpen, setMetricPickerOpen] = useState(false);
  const [isLoading, setIsLoading] = useState(false);
  const searchInputRef = useRef<HTMLInputElement>(null);

  const loadMetricList = async () => {
    try {
      const timeRange = timeFilterToTimeRange(timeFilter);
      const svcs = selectedService && selectedService !== 'ALL' ? [selectedService] : undefined;

      const table = await runMetrics({ time_range: timeRange, services: svcs });
      const rawRows = tableToObjects<MetricMeta>(table);
      const dedupedMap = new Map<string, MetricMeta>();
      for (const row of rawRows) {
        if (!row.metric_name) continue;
        const existing = dedupedMap.get(row.metric_name);
        if (!existing || (!existing.metric_unit && row.metric_unit)) {
          dedupedMap.set(row.metric_name, row);
        }
      }
      const rows = Array.from(dedupedMap.values()).sort((a, b) =>
        a.metric_name.localeCompare(b.metric_name)
      );
      setMetricList(rows);
      if (rows.length > 0 && (!selectedMetric || !rows.some((m) => m.metric_name === selectedMetric))) {
        setSelectedMetric(rows[0].metric_name);
      }
    } catch (err) {
      console.error('Failed to load metric list:', err);
    }
  };

  const loadSeries = async () => {
    if (!selectedMetric) return;
    setIsLoading(true);
    try {
      const timeRange = timeFilterToTimeRange(timeFilter);
      const svcs = selectedService && selectedService !== 'ALL' ? [selectedService] : undefined;

      const table = await runMetrics({
        time_range: timeRange,
        services: svcs,
        metric_name: selectedMetric,
        aggregation,
        step_seconds: 60,
      });
      setSeriesData(tableToObjects(table));
    } catch (err) {
      console.error('Failed to query metric series:', err);
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    loadMetricList();
  }, [endpoint, selectedService, timeFilter, refreshTrigger]);

  useEffect(() => {
    loadSeries();
  }, [endpoint, selectedMetric, aggregation, selectedService, timeFilter, refreshTrigger]);

  const filteredMetrics = metricList.filter((m) => {
    const q = searchTerm.trim().toLowerCase();
    if (!q) return true;
    return (
      m.metric_name.toLowerCase().includes(q) ||
      (m.metric_type && m.metric_type.toLowerCase().includes(q)) ||
      (m.metric_unit && m.metric_unit.toLowerCase().includes(q))
    );
  });

  useEffect(() => {
    if (metricPickerOpen) {
      const id = requestAnimationFrame(() => searchInputRef.current?.focus());
      return () => cancelAnimationFrame(id);
    }
  }, [metricPickerOpen]);

  const currentMeta = metricList.find((m) => m.metric_name === selectedMetric);
  const isSum = aggregation === 'sum';

  const values = seriesData.map((d) => Number(d.value) || 0);
  const totalPoints = seriesData.reduce((acc, d) => acc + (Number(d.point_count) || 1), 0);
  const latest = values.length > 0 ? values[values.length - 1] : 0;
  const totalSum = values.reduce((a, b) => a + b, 0);
  const avg = values.length > 0 ? totalSum / values.length : 0;
  const max = values.length > 0 ? Math.max(...values) : 0;
  const min = values.length > 0 ? Math.min(...values) : 0;

  const formatStatValue = (val: number): string =>
    formatMetricValue(val, currentMeta?.metric_unit, metricsConfig);

  return (
    <div className="space-y-4">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <h1 className="text-base font-semibold tracking-tight text-foreground">Metrics</h1>
          <Badge variant="secondary" className="tabular-nums">
            {metricList.length}
          </Badge>
        </div>
      </div>

      {/* Query Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2.5 rounded-md border border-border bg-card px-3 py-2">
        <div className="flex flex-wrap items-center gap-2.5">
          <Select value={selectedService} onValueChange={onServiceChange}>
            <SelectTrigger className="w-[170px] h-7">
              <SelectValue placeholder="All Services" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="ALL">All Services ({services.length})</SelectItem>
              {services.map((svc) => (
                <SelectItem key={svc} value={svc}>
                  {svc}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>

          <Popover open={metricPickerOpen} onOpenChange={setMetricPickerOpen}>
            <PopoverTrigger asChild>
              <Button
                variant="outline"
                role="combobox"
                aria-expanded={metricPickerOpen}
                className="w-[300px] h-7 justify-between px-2.5 font-mono text-xs font-normal"
              >
                <span className="truncate">
                  {selectedMetric || 'Select metric...'}
                </span>
                <ChevronDown className="h-3.5 w-3.5 shrink-0 opacity-60 ml-2" />
              </Button>
            </PopoverTrigger>
            <PopoverContent align="start" className="w-[360px] p-0">
              <div className="flex items-center border-b border-border px-2.5 py-2 gap-1.5">
                <Search className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
                <Input
                  ref={searchInputRef}
                  type="text"
                  placeholder="Search metrics..."
                  value={searchTerm}
                  onChange={(e) => setSearchTerm(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && filteredMetrics.length > 0) {
                      e.preventDefault();
                      setSelectedMetric(filteredMetrics[0].metric_name);
                      setMetricPickerOpen(false);
                    }
                  }}
                  className="h-6 border-0 bg-transparent px-1 py-0 text-xs font-mono shadow-none focus-visible:ring-0"
                />
                {searchTerm && (
                  <button
                    type="button"
                    onClick={() => setSearchTerm('')}
                    className="text-muted-foreground hover:text-foreground p-0.5"
                    aria-label="Clear search"
                  >
                    <X className="h-3 w-3" />
                  </button>
                )}
              </div>

              <div className="max-h-72 overflow-y-auto p-1">
                {filteredMetrics.length === 0 ? (
                  <div className="py-6 text-center text-xs text-muted-foreground">
                    No metrics matching &ldquo;{searchTerm}&rdquo;
                  </div>
                ) : (
                  filteredMetrics.map((m) => {
                    const isSelected = m.metric_name === selectedMetric;
                    return (
                      <button
                        key={m.metric_name}
                        type="button"
                        onClick={() => {
                          setSelectedMetric(m.metric_name);
                          setMetricPickerOpen(false);
                        }}
                        className={`w-full flex items-center justify-between gap-2 rounded-sm px-2 py-1.5 text-left text-xs font-mono transition-colors ${
                          isSelected
                            ? 'bg-accent text-accent-foreground'
                            : 'hover:bg-accent/60 text-foreground'
                        }`}
                      >
                        <div className="flex items-center gap-1.5 min-w-0">
                          <Check
                            className={`h-3.5 w-3.5 shrink-0 ${
                              isSelected ? 'opacity-100 text-primary' : 'opacity-0'
                            }`}
                          />
                          <span className="truncate">{m.metric_name}</span>
                        </div>
                        <span className="text-[10px] text-muted-foreground shrink-0">
                          {m.metric_type}
                          {m.metric_unit ? ` · ${m.metric_unit}` : ''}
                        </span>
                      </button>
                    );
                  })
                )}
              </div>

              <div className="border-t border-border px-2.5 py-1.5 text-[10px] font-mono text-muted-foreground flex items-center justify-between">
                <span>
                  {filteredMetrics.length} of {metricList.length} metrics
                </span>
                <span>Enter to select</span>
              </div>
            </PopoverContent>
          </Popover>

          <Select value={aggregation} onValueChange={(v) => setAggregation(v as AggregationFn)}>
            <SelectTrigger className="w-[96px] h-7 font-mono">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="avg">avg</SelectItem>
              <SelectItem value="sum">sum</SelectItem>
              <SelectItem value="min">min</SelectItem>
              <SelectItem value="max">max</SelectItem>
              <SelectItem value="count">count</SelectItem>
            </SelectContent>
          </Select>

          {currentMeta && (
            <div className="flex items-center gap-1.5">
              <Badge variant="outline">{currentMeta.metric_type}</Badge>
              {currentMeta.metric_unit && <Badge variant="secondary">{currentMeta.metric_unit}</Badge>}
            </div>
          )}
        </div>

        <Button variant="outline" size="sm" onClick={loadSeries} disabled={isLoading}>
          <RefreshCw className={`h-3.5 w-3.5 ${isLoading ? 'animate-spin' : ''}`} />
          Run Query
        </Button>
      </div>

      {/* Stat Strip */}
      <div className="grid grid-cols-2 md:grid-cols-5 gap-3">
        <Card>
          <CardContent className="p-3">
            <div className="text-[11px] text-muted-foreground">Latest</div>
            <div className="mt-1 text-lg font-semibold font-mono tabular-nums text-foreground">
              {formatStatValue(latest)}
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-3">
            <div className="text-[11px] text-muted-foreground">{isSum ? 'Total Sum' : 'Average'}</div>
            <div className="mt-1 text-lg font-semibold font-mono tabular-nums text-foreground">
              {formatStatValue(isSum ? totalSum : avg)}
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-3">
            <div className="text-[11px] text-muted-foreground">Max</div>
            <div className="mt-1 text-lg font-semibold font-mono tabular-nums text-amber-400">
              {formatStatValue(max)}
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-3">
            <div className="text-[11px] text-muted-foreground">{isSum ? 'Avg / Bucket' : 'Min'}</div>
            <div className="mt-1 text-lg font-semibold font-mono tabular-nums text-emerald-400">
              {formatStatValue(isSum ? avg : min)}
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-3">
            <div className="text-[11px] text-muted-foreground">Data Points</div>
            <div className="mt-1 text-lg font-semibold font-mono tabular-nums text-foreground">
              {totalPoints.toLocaleString()}
            </div>
          </CardContent>
        </Card>
      </div>

      {/* Time Series Chart */}
      <Card>
        <CardContent className="p-4">
          <MetricTimeSeries
            metricName={selectedMetric}
            metricUnit={currentMeta?.metric_unit}
            metricsConfig={metricsConfig}
            data={seriesData}
          />
        </CardContent>
      </Card>
    </div>
  );
};
