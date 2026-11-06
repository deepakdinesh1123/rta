import React, { useState, useEffect, useRef } from 'react';
import * as Plot from '@observablehq/plot';
import { dbClient } from '../../db/mosaic';
import { MarkType, UserChartSpec } from '../../types/chartSpec';
import { resolveStorageUrls } from '../../db/sources';
import { toReadParquetSql } from '../../db/queries';
import { DEFAULT_BACKEND_URL } from '../../config';
import { Sliders, Code, Play, Copy, Check } from 'lucide-react';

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

  // Run SQL to fetch data for the custom chart
  const runCustomQuery = async () => {
    setError(null);
    try {
      const urls = await resolveStorageUrls(table, endpoint);
      if (urls.length === 0) {
        setPreviewData([]);
        return;
      }
      const sourceSql = toReadParquetSql(urls, table);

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
            to_timestamp(time_unix_nano / 1000000000.0) AS x,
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
    runCustomQuery();
  }, [table, markType, xChannel, yChannel, fillChannel, endpoint]);

  // Render the Observable Plot whenever preview data updates
  useEffect(() => {
    if (!chartRef.current || previewData.length === 0) return;
    chartRef.current.innerHTML = '';

    try {
      const marks: any[] = [];
      if (markType === 'rectY') {
        marks.push(
          Plot.rectY(previewData, {
            x: 'x',
            y: 'y',
            fill: 'fill',
            tip: true,
          })
        );
      } else if (markType === 'line') {
        marks.push(
          Plot.lineY(previewData, {
            x: 'x',
            y: 'y',
            stroke: 'fill',
            tip: true,
          })
        );
      } else if (markType === 'area') {
        marks.push(
          Plot.areaY(previewData, {
            x: 'x',
            y: 'y',
            fill: 'fill',
            fillOpacity: 0.3,
            tip: true,
          })
        );
      } else {
        marks.push(
          Plot.dot(previewData, {
            x: 'x',
            y: 'y',
            fill: 'fill',
            tip: true,
          })
        );
      }

      marks.push(Plot.ruleY([0], { stroke: '#334155' }));

      const plot = Plot.plot({
        height: 260,
        style: {
          background: 'transparent',
          color: '#94a3b8',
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
    channels: {
      x: xChannel,
      y: yChannel,
      fill: fillChannel,
    },
  };

  const copySpec = () => {
    navigator.clipboard.writeText(JSON.stringify(currentSpec, null, 2));
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
      {/* Configuration Controls (Left) */}
      <div className="lg:col-span-5 bg-slate-900 border border-slate-800 rounded-xl p-5 space-y-4">
        <div className="flex items-center gap-2 text-white font-semibold text-sm border-b border-slate-800 pb-3">
          <Sliders className="w-4 h-4 text-indigo-400" />
          Declarative Chart Configuration
        </div>

        <div className="space-y-3 text-xs">
          <div>
            <label className="text-slate-400 block mb-1">Chart Title</label>
            <input
              type="text"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              className="w-full bg-slate-950 border border-slate-800 rounded px-2.5 py-1.5 text-slate-200"
            />
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="text-slate-400 block mb-1">Table</label>
              <select
                value={table}
                onChange={(e) => setTable(e.target.value as any)}
                className="w-full bg-slate-950 border border-slate-800 rounded px-2.5 py-1.5 text-slate-200"
              >
                <option value="traces">traces</option>
                <option value="metrics">metrics</option>
              </select>
            </div>

            <div>
              <label className="text-slate-400 block mb-1">Mark Type</label>
              <select
                value={markType}
                onChange={(e) => setMarkType(e.target.value as any)}
                className="w-full bg-slate-950 border border-slate-800 rounded px-2.5 py-1.5 text-slate-200 font-mono"
              >
                <option value="rectY">rectY (Histogram)</option>
                <option value="line">line (Time Series)</option>
                <option value="area">area (Area Stack)</option>
                <option value="dot">dot (Scatter Plot)</option>
              </select>
            </div>
          </div>

          <div>
            <label className="text-slate-400 block mb-1">X-Axis Channel</label>
            <input
              type="text"
              value={xChannel}
              onChange={(e) => setXChannel(e.target.value)}
              list="x-columns"
              className="w-full bg-slate-950 border border-slate-800 rounded px-2.5 py-1.5 text-slate-200 font-mono"
            />
            <datalist id="x-columns">
              {availableColumns.map((col) => (
                <option key={col} value={col} />
              ))}
            </datalist>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="text-slate-400 block mb-1">Y-Axis Channel</label>
              <input
                type="text"
                value={yChannel}
                onChange={(e) => setYChannel(e.target.value)}
                className="w-full bg-slate-950 border border-slate-800 rounded px-2.5 py-1.5 text-slate-200 font-mono"
              />
            </div>

            <div>
              <label className="text-slate-400 block mb-1">Fill / Color Channel</label>
              <input
                type="text"
                value={fillChannel}
                onChange={(e) => setFillChannel(e.target.value)}
                className="w-full bg-slate-950 border border-slate-800 rounded px-2.5 py-1.5 text-slate-200 font-mono"
              />
            </div>
          </div>

          <button
            onClick={runCustomQuery}
            className="w-full mt-2 flex items-center justify-center gap-2 bg-indigo-600 hover:bg-indigo-500 text-white font-medium py-2 rounded-lg transition"
          >
            <Play className="w-3.5 h-3.5 fill-current" />
            Update Preview
          </button>
        </div>
      </div>

      {/* Chart Preview & JSON Spec (Right) */}
      <div className="lg:col-span-7 space-y-4">
        {/* Rendered Chart */}
        <div className="bg-slate-900 border border-slate-800 rounded-xl p-5">
          <h3 className="text-sm font-semibold text-white mb-2">{title}</h3>
          {error ? (
            <div className="bg-rose-500/10 text-rose-400 border border-rose-500/20 p-3 rounded text-xs font-mono">
              {error}
            </div>
          ) : (
            <div ref={chartRef} className="w-full overflow-hidden" />
          )}
        </div>

        {/* Declarative Spec Viewer */}
        <div className="bg-slate-900 border border-slate-800 rounded-xl p-4">
          <div className="flex items-center justify-between mb-2">
            <span className="text-xs font-semibold uppercase tracking-wider text-slate-400 flex items-center gap-1.5">
              <Code className="w-3.5 h-3.5 text-indigo-400" />
              Declarative JSON Specification
            </span>
            <button
              onClick={copySpec}
              className="flex items-center gap-1 px-2.5 py-1 bg-slate-800 hover:bg-slate-700 text-slate-300 rounded text-xs transition"
            >
              {copied ? <Check className="w-3 h-3 text-emerald-400" /> : <Copy className="w-3 h-3" />}
              {copied ? 'Copied' : 'Copy Spec'}
            </button>
          </div>
          <pre className="bg-slate-950 p-3 rounded-lg border border-slate-800 text-[11px] font-mono text-indigo-300 overflow-x-auto max-h-48">
            {JSON.stringify(currentSpec, null, 2)}
          </pre>
        </div>
      </div>
    </div>
  );
};

