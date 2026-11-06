import React, { useState } from 'react';
import { Activity, BarChart2, Database, Sliders, Settings, CheckCircle2, AlertCircle } from 'lucide-react';
import { DEFAULT_BACKEND_URL, DEFAULT_BUCKET } from '../../config';

export type TabType = 'traces' | 'metrics' | 'builder' | 'sql';

interface NavigationProps {
  activeTab: TabType;
  onTabChange: (tab: TabType) => void;
  services: string[];
  selectedService: string;
  onServiceChange: (service: string) => void;
  isConnected: boolean;
  endpoint: string;
  bucket: string;
  onConfigChange: (endpoint: string, bucket: string) => void;
}

export const Navigation: React.FC<NavigationProps> = ({
  activeTab,
  onTabChange,
  services,
  selectedService,
  onServiceChange,
  isConnected,
  endpoint,
  bucket,
  onConfigChange,
}) => {
  const [showSettings, setShowSettings] = useState(false);
  const [tempEndpoint, setTempEndpoint] = useState(endpoint);
  const [tempBucket, setTempBucket] = useState(bucket);

  const handleSaveSettings = () => {
    onConfigChange(tempEndpoint, tempBucket);
    setShowSettings(false);
  };

  return (
    <header className="border-b border-slate-800 bg-slate-900/80 backdrop-blur sticky top-0 z-30">
      <div className="max-w-7xl mx-auto px-4 h-14 flex items-center justify-between gap-4">
        {/* Brand */}
        <div className="flex items-center gap-3">
          <div className="bg-indigo-600/20 text-indigo-400 p-1.5 rounded-lg border border-indigo-500/30">
            <Activity className="w-5 h-5" />
          </div>
          <div>
            <span className="font-bold tracking-tight text-white flex items-center gap-2">
              RTA <span className="text-xs px-1.5 py-0.5 rounded bg-indigo-500/10 text-indigo-400 border border-indigo-500/20">DuckDB-Wasm</span>
            </span>
          </div>
        </div>

        {/* Tab Switcher */}
        <nav className="flex items-center bg-slate-950 p-1 rounded-lg border border-slate-800 text-sm">
          <button
            onClick={() => onTabChange('traces')}
            className={`flex items-center gap-2 px-3 py-1.5 rounded-md font-medium transition ${
              activeTab === 'traces'
                ? 'bg-indigo-600 text-white shadow-sm'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <Activity className="w-4 h-4" />
            Traces
          </button>

          <button
            onClick={() => onTabChange('metrics')}
            className={`flex items-center gap-2 px-3 py-1.5 rounded-md font-medium transition ${
              activeTab === 'metrics'
                ? 'bg-indigo-600 text-white shadow-sm'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <BarChart2 className="w-4 h-4" />
            Metrics
          </button>

          <button
            onClick={() => onTabChange('builder')}
            className={`flex items-center gap-2 px-3 py-1.5 rounded-md font-medium transition ${
              activeTab === 'builder'
                ? 'bg-indigo-600 text-white shadow-sm'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <Sliders className="w-4 h-4" />
            Chart Builder
          </button>

          <button
            onClick={() => onTabChange('sql')}
            className={`flex items-center gap-2 px-3 py-1.5 rounded-md font-medium transition ${
              activeTab === 'sql'
                ? 'bg-indigo-600 text-white shadow-sm'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <Database className="w-4 h-4" />
            SQL Console
          </button>
        </nav>

        {/* Controls: Service filter + Connection Indicator + Settings */}
        <div className="flex items-center gap-3">
          {/* Service Dropdown */}
          <div className="flex items-center gap-2 text-xs">
            <span className="text-slate-400">Service:</span>
            <select
              value={selectedService}
              onChange={(e) => onServiceChange(e.target.value)}
              className="bg-slate-950 border border-slate-800 rounded px-2.5 py-1 text-slate-200 text-xs focus:outline-none focus:border-indigo-500"
            >
              <option value="ALL">All Services</option>
              {services.map((svc) => (
                <option key={svc} value={svc}>
                  {svc}
                </option>
              ))}
            </select>
          </div>

          {/* Backend Connection Status Pill */}
          <div
            title={`Backend: ${endpoint}`}
            className={`flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs border ${
              isConnected
                ? 'bg-emerald-500/10 text-emerald-400 border-emerald-500/20'
                : 'bg-amber-500/10 text-amber-400 border-amber-500/20'
            }`}
          >
            {isConnected ? <CheckCircle2 className="w-3.5 h-3.5" /> : <AlertCircle className="w-3.5 h-3.5" />}
            <span>{isConnected ? 'Backend Proxy Active' : 'Connecting...'}</span>
          </div>

          {/* Settings Button */}
          <button
            onClick={() => setShowSettings(!showSettings)}
            className="p-1.5 rounded hover:bg-slate-800 text-slate-400 hover:text-slate-200 transition"
            title="Configure S3 endpoint"
          >
            <Settings className="w-4 h-4" />
          </button>
        </div>
      </div>

      {/* Settings Modal */}
      {showSettings && (
        <div className="border-t border-slate-800 bg-slate-900/95 p-4 max-w-7xl mx-auto flex items-center justify-between gap-4">
          <div className="flex items-center gap-4 text-xs">
            <div className="flex items-center gap-2">
              <label className="text-slate-400">Backend Endpoint:</label>
              <input
                type="text"
                value={tempEndpoint}
                onChange={(e) => setTempEndpoint(e.target.value)}
                className="bg-slate-950 border border-slate-800 rounded px-2 py-1 text-slate-200 w-64"
                placeholder={DEFAULT_BACKEND_URL}
              />
            </div>

            <div className="flex items-center gap-2">
              <label className="text-slate-400">Bucket Name:</label>
              <input
                type="text"
                value={tempBucket}
                onChange={(e) => setTempBucket(e.target.value)}
                className="bg-slate-950 border border-slate-800 rounded px-2 py-1 text-slate-200 w-44"
                placeholder={DEFAULT_BUCKET}
              />
            </div>
          </div>

          <div className="flex items-center gap-2">
            <button
              onClick={() => setShowSettings(false)}
              className="px-3 py-1 rounded text-xs text-slate-400 hover:text-slate-200"
            >
              Cancel
            </button>
            <button
              onClick={handleSaveSettings}
              className="px-3 py-1 rounded text-xs bg-indigo-600 text-white font-medium hover:bg-indigo-500 transition"
            >
              Reconnect
            </button>
          </div>
        </div>
      )}
    </header>
  );
};

