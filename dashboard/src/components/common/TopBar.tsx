import React, { useState } from 'react';
import {
  Clock,
  RefreshCw,
  Server,
  Calendar,
  X,
  Check,
} from 'lucide-react';
import { TimeRangeFilter, TimeRangePreset } from '../../db/queries';

export type RefreshInterval = 'off' | '10s' | '30s' | '1m';

interface TopBarProps {
  services: string[];
  selectedService: string;
  onServiceChange: (service: string) => void;
  timeFilter: TimeRangeFilter;
  onTimeFilterChange: (filter: TimeRangeFilter) => void;
  refreshInterval: RefreshInterval;
  onRefreshIntervalChange: (interval: RefreshInterval) => void;
  onRefresh: () => void;
  isRefreshing: boolean;
}

export const TopBar: React.FC<TopBarProps> = ({
  services,
  selectedService,
  onServiceChange,
  timeFilter,
  onTimeFilterChange,
  refreshInterval,
  onRefreshIntervalChange,
  onRefresh,
  isRefreshing,
}) => {
  const [showCustomPicker, setShowCustomPicker] = useState(false);
  const [customStart, setCustomStart] = useState(timeFilter.customStart || '2026-10-21T12:00');
  const [customEnd, setCustomEnd] = useState(timeFilter.customEnd || '2026-10-21T16:00');

  const handlePresetSelect = (preset: TimeRangePreset) => {
    if (preset === 'custom') {
      setShowCustomPicker(true);
    } else {
      setShowCustomPicker(false);
      onTimeFilterChange({
        preset,
        customStart: null,
        customEnd: null,
      });
    }
  };

  const handleApplyCustom = (e: React.FormEvent) => {
    e.preventDefault();
    onTimeFilterChange({
      preset: 'custom',
      customStart,
      customEnd,
    });
    setShowCustomPicker(false);
  };

  return (
    <header className="h-14 bg-slate-900/90 border-b border-slate-800/80 px-4 flex items-center justify-between gap-4 sticky top-0 z-20 backdrop-blur">
      {/* Left: Global Service & Environment Selector */}
      <div className="flex items-center gap-3">
        {/* Environment Tag */}
        <div className="flex items-center gap-1.5 px-2 py-0.5 rounded bg-emerald-500/10 border border-emerald-500/20 text-emerald-400 text-[11px] font-mono font-medium">
          <span className="w-1.5 h-1.5 rounded-full bg-emerald-400" />
          env:production
        </div>

        {/* Service Dropdown */}
        <div className="flex items-center gap-1.5 bg-slate-950 border border-slate-800 rounded-lg px-2.5 py-1 text-xs">
          <Server className="w-3.5 h-3.5 text-slate-400" />
          <span className="text-slate-400 font-medium">Service:</span>
          <select
            value={selectedService}
            onChange={(e) => onServiceChange(e.target.value)}
            className="bg-transparent text-slate-200 text-xs font-medium focus:outline-none cursor-pointer pr-1"
          >
            <option value="ALL" className="bg-slate-900 text-slate-200">
              All Services ({services.length})
            </option>
            {services.map((svc) => (
              <option key={svc} value={svc} className="bg-slate-900 text-slate-200">
                {svc}
              </option>
            ))}
          </select>
        </div>
      </div>

      {/* Right: Time Range, Auto-Refresh & Refresh Button */}
      <div className="flex items-center gap-2.5 relative">
        {/* Time Range Selector */}
        <div className="flex items-center bg-slate-950 border border-slate-800 rounded-lg p-0.5 text-xs">
          {(
            [
              { id: '1h', label: '1h' },
              { id: '2h', label: '2h' },
              { id: '24h', label: '24h' },
              { id: '7d', label: '7d' },
              { id: '14d', label: '14d' },
              { id: 'all', label: 'All' },
            ] as const
          ).map((preset) => (
            <button
              key={preset.id}
              onClick={() => handlePresetSelect(preset.id)}
              className={`px-2 py-1 rounded text-[11px] font-medium transition ${
                timeFilter.preset === preset.id
                  ? 'bg-indigo-600 text-white shadow-sm'
                  : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              {preset.label}
            </button>
          ))}

          {/* Custom Date Range Trigger */}
          <button
            onClick={() => setShowCustomPicker(!showCustomPicker)}
            className={`px-2 py-1 rounded text-[11px] font-medium transition flex items-center gap-1 ${
              timeFilter.preset === 'custom'
                ? 'bg-indigo-600 text-white shadow-sm font-semibold'
                : 'text-slate-400 hover:text-slate-200'
            }`}
            title="Specify custom time range"
          >
            <Calendar className="w-3 h-3" />
            <span>
              {timeFilter.preset === 'custom' && timeFilter.customStart
                ? `${timeFilter.customStart.slice(5, 10)} - ${timeFilter.customEnd?.slice(5, 10) || 'Now'}`
                : 'Custom'}
            </span>
          </button>
        </div>

        {/* Custom Time Range Popover Modal */}
        {showCustomPicker && (
          <div className="absolute right-32 top-12 bg-slate-900 border border-slate-700/80 rounded-xl p-4 shadow-2xl z-50 w-84 text-xs font-sans backdrop-blur-md">
            <div className="flex items-center justify-between border-b border-slate-800 pb-2 mb-3">
              <span className="font-semibold text-slate-200 flex items-center gap-1.5">
                <Calendar className="w-4 h-4 text-indigo-400" />
                Select Custom Time Range
              </span>
              <button
                onClick={() => setShowCustomPicker(false)}
                className="text-slate-400 hover:text-white p-0.5 rounded"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <form onSubmit={handleApplyCustom} className="space-y-3">
              <div>
                <label className="block text-[11px] font-mono text-slate-400 mb-1">
                  Start Date & Time (UTC):
                </label>
                <input
                  type="datetime-local"
                  value={customStart}
                  onChange={(e) => setCustomStart(e.target.value)}
                  className="w-full px-2.5 py-1.5 bg-slate-950 border border-slate-700 rounded-lg text-slate-200 text-xs font-mono focus:outline-none focus:border-indigo-500"
                  required
                />
              </div>

              <div>
                <label className="block text-[11px] font-mono text-slate-400 mb-1">
                  End Date & Time (UTC):
                </label>
                <input
                  type="datetime-local"
                  value={customEnd}
                  onChange={(e) => setCustomEnd(e.target.value)}
                  className="w-full px-2.5 py-1.5 bg-slate-950 border border-slate-700 rounded-lg text-slate-200 text-xs font-mono focus:outline-none focus:border-indigo-500"
                  required
                />
              </div>

              {/* Quick shortcut tags */}
              <div className="pt-1 border-t border-slate-800">
                <span className="text-[10px] text-slate-400 block mb-1.5">Quick Presets:</span>
                <div className="flex flex-wrap gap-1">
                  <button
                    type="button"
                    onClick={() => {
                      setCustomStart('2026-10-21T12:00');
                      setCustomEnd('2026-10-21T16:00');
                    }}
                    className="px-2 py-0.5 rounded bg-rose-500/10 text-rose-300 border border-rose-500/20 text-[10px] hover:bg-rose-500/20"
                  >
                    Day 3 Outage (5-10s Peak)
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setCustomStart('2026-10-10T00:00');
                      setCustomEnd('2026-10-17T23:59');
                    }}
                    className="px-2 py-0.5 rounded bg-slate-800 text-slate-300 text-[10px] hover:bg-slate-700"
                  >
                    Week 1
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setCustomStart('2026-10-18T00:00');
                      setCustomEnd('2026-10-25T23:59');
                    }}
                    className="px-2 py-0.5 rounded bg-slate-800 text-slate-300 text-[10px] hover:bg-slate-700"
                  >
                    Week 2
                  </button>
                </div>
              </div>

              {/* Buttons */}
              <div className="flex items-center justify-end gap-2 pt-2 border-t border-slate-800">
                <button
                  type="button"
                  onClick={() => setShowCustomPicker(false)}
                  className="px-3 py-1.5 bg-slate-800 hover:bg-slate-700 text-slate-300 rounded-lg text-xs"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  className="px-3 py-1.5 bg-indigo-600 hover:bg-indigo-500 text-white rounded-lg text-xs font-semibold flex items-center gap-1 shadow-sm"
                >
                  <Check className="w-3.5 h-3.5" />
                  Apply Range
                </button>
              </div>
            </form>
          </div>
        )}

        {/* Auto Refresh dropdown */}
        <div className="flex items-center gap-1 bg-slate-950 border border-slate-800 rounded-lg px-2 py-1 text-xs">
          <Clock className="w-3.5 h-3.5 text-slate-400" />
          <select
            value={refreshInterval}
            onChange={(e) => onRefreshIntervalChange(e.target.value as RefreshInterval)}
            className="bg-transparent text-slate-300 text-xs focus:outline-none cursor-pointer"
          >
            <option value="off" className="bg-slate-900">Off</option>
            <option value="10s" className="bg-slate-900">10s</option>
            <option value="30s" className="bg-slate-900">30s</option>
            <option value="1m" className="bg-slate-900">1m</option>
          </select>
        </div>

        {/* Refresh Button */}
        <button
          onClick={onRefresh}
          disabled={isRefreshing}
          className="p-1.5 rounded-lg bg-indigo-600 hover:bg-indigo-500 text-white text-xs font-medium transition flex items-center gap-1 shadow-sm disabled:opacity-50"
          title="Refresh Telemetry Data"
        >
          <RefreshCw className={`w-3.5 h-3.5 ${isRefreshing ? 'animate-spin' : ''}`} />
          <span className="hidden sm:inline pr-1">Refresh</span>
        </button>
      </div>
    </header>
  );
};
