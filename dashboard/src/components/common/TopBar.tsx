import React, { useState } from 'react';
import { Clock, RefreshCw, Server, Calendar, Check } from 'lucide-react';
import { TimeRangeFilter } from '@/db/queryClient';
import { PresetItem } from '@/db/sources';
import { cn } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Input } from '@/components/ui/input';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Separator } from '@/components/ui/separator';

export type RefreshInterval = 'off' | '10s' | '30s' | '1m';

interface TopBarProps {
  environment?: string;
  services: string[];
  selectedService: string;
  onServiceChange: (service: string) => void;
  timeFilter: TimeRangeFilter;
  onTimeFilterChange: (filter: TimeRangeFilter) => void;
  presets?: PresetItem[];
  refreshInterval: RefreshInterval;
  onRefreshIntervalChange: (interval: RefreshInterval) => void;
  onRefresh: () => void;
  isRefreshing: boolean;
}

export const TopBar: React.FC<TopBarProps> = ({
  environment,
  services,
  selectedService,
  onServiceChange,
  timeFilter,
  onTimeFilterChange,
  presets,
  refreshInterval,
  onRefreshIntervalChange,
  onRefresh,
  isRefreshing,
}) => {
  const [customOpen, setCustomOpen] = useState(false);
  const nowISO = () => new Date().toISOString().slice(0, 16);
  const oneHourAgoISO = () => new Date(Date.now() - 3600_000).toISOString().slice(0, 16);

  const [customStart, setCustomStart] = useState(timeFilter.customStart || oneHourAgoISO());
  const [customEnd, setCustomEnd] = useState(timeFilter.customEnd || nowISO());

  const presetsList = presets || [];

  const handlePresetSelect = (preset: PresetItem) => {
    setCustomOpen(false);
    onTimeFilterChange({
      preset: preset.id,
      bucketInterval: preset.bucket_interval,
      durationSeconds: preset.duration_seconds,
      customStart: null,
      customEnd: null,
    });
  };

  const handleApplyCustom = (e: React.FormEvent) => {
    e.preventDefault();
    onTimeFilterChange({
      preset: 'custom',
      customStart,
      customEnd,
    });
    setCustomOpen(false);
  };

  return (
    <header className="sticky top-0 z-20 flex h-12 shrink-0 items-center justify-between gap-3 border-b border-border bg-card/90 px-4 backdrop-blur-sm">
      {/* Left: Service Scope & Environment */}
      <div className="flex items-center gap-2.5 min-w-0">
        {environment && (
          <Badge variant="outline" className="hidden sm:inline-flex text-[10px] py-0.5">
            {environment}
          </Badge>
        )}

        <div className="flex items-center gap-1.5">
          <Server className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
          <Select value={selectedService} onValueChange={onServiceChange}>
            <SelectTrigger className="w-[180px] h-7 text-xs">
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
        </div>
      </div>

      {/* Right: Time Range, Auto-Refresh & Manual Refresh */}
      <div className="flex items-center gap-2">
        {/* Segmented Preset Picker */}
        <div className="flex items-center rounded-sm border border-border bg-background p-0.5">
          {presetsList.map((preset) => (
            <button
              key={preset.id}
              onClick={() => handlePresetSelect(preset)}
              className={cn(
                'rounded-[3px] px-2 py-1 text-[11px] font-medium font-mono transition-colors cursor-pointer',
                timeFilter.preset === preset.id
                  ? 'bg-secondary text-foreground'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              {preset.label}
            </button>
          ))}

          {/* Custom UTC Range Popover */}
          <Popover open={customOpen} onOpenChange={setCustomOpen}>
            <PopoverTrigger asChild>
              <button
                className={cn(
                  'flex items-center gap-1 rounded-[3px] px-2 py-1 text-[11px] font-medium transition-colors cursor-pointer',
                  timeFilter.preset === 'custom'
                    ? 'bg-secondary text-foreground'
                    : 'text-muted-foreground hover:text-foreground'
                )}
                title="Custom UTC time range"
              >
                <Calendar className="h-3 w-3" />
                <span className="font-mono">
                  {timeFilter.preset === 'custom' && timeFilter.customStart
                    ? `${timeFilter.customStart.slice(5, 10)} – ${timeFilter.customEnd?.slice(5, 10) || 'Now'}`
                    : 'Custom'}
                </span>
              </button>
            </PopoverTrigger>
            <PopoverContent align="end" className="w-80">
              <div className="mb-3 flex items-center gap-1.5 text-xs font-semibold text-foreground">
                <Calendar className="h-3.5 w-3.5 text-primary" />
                Custom Time Range (UTC)
              </div>
              <form onSubmit={handleApplyCustom} className="space-y-3">
                <div className="space-y-1">
                  <label className="text-[11px] text-muted-foreground">Start</label>
                  <Input
                    type="datetime-local"
                    value={customStart}
                    onChange={(e) => setCustomStart(e.target.value)}
                    className="font-mono h-7"
                    required
                  />
                </div>
                <div className="space-y-1">
                  <label className="text-[11px] text-muted-foreground">End</label>
                  <Input
                    type="datetime-local"
                    value={customEnd}
                    onChange={(e) => setCustomEnd(e.target.value)}
                    className="font-mono h-7"
                    required
                  />
                </div>
                <Separator />
                <div className="flex justify-end gap-2">
                  <Button type="button" variant="ghost" size="sm" onClick={() => setCustomOpen(false)}>
                    Cancel
                  </Button>
                  <Button type="submit" size="sm">
                    <Check className="h-3 w-3" />
                    Apply
                  </Button>
                </div>
              </form>
            </PopoverContent>
          </Popover>
        </div>

        {/* Auto-Refresh Interval */}
        <div className="flex items-center">
          <Select
            value={refreshInterval}
            onValueChange={(v) => onRefreshIntervalChange(v as RefreshInterval)}
          >
            <SelectTrigger className="w-[82px] h-7 text-[11px] font-mono">
              <Clock className="h-3 w-3 text-muted-foreground mr-1 shrink-0" />
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="off">Off</SelectItem>
              <SelectItem value="10s">10s</SelectItem>
              <SelectItem value="30s">30s</SelectItem>
              <SelectItem value="1m">1m</SelectItem>
            </SelectContent>
          </Select>
        </div>

        {/* Manual Refresh */}
        <Button
          variant="outline"
          size="sm"
          onClick={onRefresh}
          disabled={isRefreshing}
          title="Refresh data"
        >
          <RefreshCw className={cn('h-3.5 w-3.5', isRefreshing && 'animate-spin')} />
          <span className="hidden sm:inline">Refresh</span>
        </Button>
      </div>
    </header>
  );
};
