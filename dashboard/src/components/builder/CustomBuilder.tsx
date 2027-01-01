import React, { useState, useEffect, useRef } from 'react';
import * as Plot from '@observablehq/plot';
import { dbClient } from '@/db/mosaic';
import { MarkType, UserChartSpec } from '@/types/chartSpec';
import { DEFAULT_BACKEND_URL } from '@/config';
import { Play, Copy, Check } from 'lucide-react';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Button } from '@/components/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';

interface CustomBuilderProps {
  endpoint?: string;
  bucket?: string;
}

const TRACE_COLUMNS = [
  'service_name',
  'span_name',
  'span_kind',
  'status_code',
  'duration_nano',
  'duration_nano / 1000000.0',
  'start_time_unix_nano',
];

const METRIC_COLUMNS = [
  'service_name',
  'metric_name',
  'metric_type',
  'value_double',
  'value_int',
  'time_unix_nano',
];

export const CustomBuilder: React.FC<CustomBuilderProps> = ({ endpoint = DEFAULT_BACKEND_URL }) => {
  const chartRef = useRef<HTMLDivElement>(null);
  const [table, setTable] = useState<'traces' | 'metrics'>('traces');
  const [markType, setMarkType] = useState<MarkType>('rectY');
  const [xChannel, setXChannel] = useState<string>('duration_nano / 1000000.0');
  const [yChannel, setYChannel] = useState<string>('count(*)');
  const [fillChannel, setFillChannel] = useState<string>('status_code');
  const [title, setTitle] = useState<string>('Custom Latency Analysis');
  const [previewData, setPreviewData] = useState<any[]>([]);
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const availableColumns = table === 'traces' ? TRACE_COLUMNS : METRIC_COLUMNS;

  const handleTableChange = (nextTable: 'traces' | 'metrics') => {
    setTable(nextTable);
    if (nextTable === 'traces') {
      setXChannel('duration_nano / 1000000.0');
      setYChannel('count(*)');
      setFillChannel('status_code');
    } else {
      setXChannel('value_double');
      setYChannel('avg(value_double)');
      setFillChannel('service_name');
    }
  };

  const runCustomQuery = async () => {
    setError(null);
    try {
      const sourceSql = `rta_lake.${table}`;
      const tsColumn = table === 'traces' ? 'start_time_unix_nano' : 'time_unix_nano';

      let sql = '';
      if (markType === 'rectY') {
        sql = `
          SELECT
            round(${xChannel}, 1) AS x,
            ${fillChannel} AS fill,
            count(*) AS y
          FROM ${sourceSql}
          GROUP BY 1, 2
          LIMIT 100;
        `;
      } else if (markType === 'line' || markType === 'area') {
        sql = `
          SELECT
            to_timestamp(${tsColumn} / 1000000000.0) AS x,
            ${yChannel} AS y,
            ${fillChannel} AS fill
          FROM ${sourceSql}
          LIMIT 200;
        `;
      } else {
        sql = `
          SELECT
            ${xChannel} AS x,
            ${yChannel} AS y,
            ${fillChannel} AS fill
          FROM ${sourceSql}
          LIMIT 100;
        `;
      }

      const res = await dbClient.query(sql);
      setPreviewData(res.rows);
    } catch (err: any) {
      setError(err?.message || String(err));
    }
  };

  useEffect(() => {
    const timer = setTimeout(() => {
      runCustomQuery();
    }, 350);
    return () => clearTimeout(timer);
  }, [table, markType, xChannel, yChannel, fillChannel, endpoint]);

  useEffect(() => {
    if (!chartRef.current || previewData.length === 0) return;
    chartRef.current.innerHTML = '';

    try {
      const marks: any[] = [];
      if (markType === 'rectY') {
        marks.push(Plot.rectY(previewData, { x: 'x', y: 'y', fill: 'fill', tip: true }));
      } else if (markType === 'line') {
        marks.push(Plot.lineY(previewData, { x: 'x', y: 'y', stroke: 'fill', tip: true }));
      } else if (markType === 'area') {
        marks.push(Plot.areaY(previewData, { x: 'x', y: 'y', fill: 'fill', fillOpacity: 0.25, tip: true }));
      } else {
        marks.push(Plot.dot(previewData, { x: 'x', y: 'y', fill: 'fill', tip: true }));
      }

      marks.push(Plot.ruleY([0], { stroke: '#22252d' }));

      const plot = Plot.plot({
        height: 260,
        style: {
          background: 'transparent',
          color: '#8b92a1',
          fontSize: '11px',
        },
        x: { grid: true, label: xChannel },
        y: { grid: true, label: yChannel },
        marks,
      });

      chartRef.current.appendChild(plot);
      return () => plot.remove();
    } catch (err: any) {
      setError(`Plot Error: ${err?.message}`);
    }
  }, [previewData, markType, xChannel, yChannel]);

  const currentSpec: UserChartSpec = {
    id: 'user-chart-1',
    title,
    table,
    markType,
    channels: { x: xChannel, y: yChannel, fill: fillChannel },
  };

  const copySpec = () => {
    navigator.clipboard.writeText(JSON.stringify(currentSpec, null, 2));
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  return (
    <div className="space-y-4">
      <h1 className="text-base font-semibold tracking-tight text-foreground">Chart Builder</h1>

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-start">
        <Card className="lg:col-span-5">
          <CardHeader>
            <CardTitle>Configuration</CardTitle>
          </CardHeader>
          <CardContent className="space-y-3 text-xs">
            <div className="space-y-1">
              <label className="text-[11px] text-muted-foreground">Chart Title</label>
              <Input value={title} onChange={(e) => setTitle(e.target.value)} />
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1">
                <label className="text-[11px] text-muted-foreground">Table</label>
                <Select value={table} onValueChange={(v) => handleTableChange(v as 'traces' | 'metrics')}>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="traces">rta_lake.traces</SelectItem>
                    <SelectItem value="metrics">rta_lake.metrics</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              <div className="space-y-1">
                <label className="text-[11px] text-muted-foreground">Mark</label>
                <Select value={markType} onValueChange={(v) => setMarkType(v as MarkType)}>
                  <SelectTrigger className="font-mono">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="rectY">rectY (Bar)</SelectItem>
                    <SelectItem value="line">line (Series)</SelectItem>
                    <SelectItem value="area">area (Area)</SelectItem>
                    <SelectItem value="dot">dot (Scatter)</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            <div className="space-y-1">
              <label className="text-[11px] text-muted-foreground">X Channel</label>
              <Input
                value={xChannel}
                onChange={(e) => setXChannel(e.target.value)}
                list="x-columns"
                className="font-mono"
              />
              <datalist id="x-columns">
                {availableColumns.map((col) => (
                  <option key={col} value={col} />
                ))}
              </datalist>
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1">
                <label className="text-[11px] text-muted-foreground">Y Channel</label>
                <Input value={yChannel} onChange={(e) => setYChannel(e.target.value)} className="font-mono" />
              </div>
              <div className="space-y-1">
                <label className="text-[11px] text-muted-foreground">Color / Group</label>
                <Input value={fillChannel} onChange={(e) => setFillChannel(e.target.value)} className="font-mono" />
              </div>
            </div>

            <Button className="w-full" onClick={runCustomQuery}>
              <Play className="h-3.5 w-3.5 fill-current" />
              Update Preview
            </Button>
          </CardContent>
        </Card>

        <div className="lg:col-span-7 space-y-4">
          <Card>
            <CardHeader>
              <CardTitle>{title}</CardTitle>
            </CardHeader>
            <CardContent>
              {error ? (
                <div className="rounded-sm border border-red-500/30 bg-red-500/10 p-3 text-xs font-mono text-red-300">
                  {error}
                </div>
              ) : (
                <div ref={chartRef} className="w-full overflow-hidden min-h-[260px]" />
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader className="py-2">
              <CardTitle>Chart Spec (JSON)</CardTitle>
              <Button variant="ghost" size="xs" onClick={copySpec}>
                {copied ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
                {copied ? 'Copied' : 'Copy'}
              </Button>
            </CardHeader>
            <CardContent>
              <pre className="rounded-sm border border-border bg-background p-3 text-[11px] font-mono text-muted-foreground overflow-x-auto max-h-48">
                {JSON.stringify(currentSpec, null, 2)}
              </pre>
            </CardContent>
          </Card>
        </div>
      </div>
    </div>
  );
};
