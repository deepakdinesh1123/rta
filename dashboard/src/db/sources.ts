import { TimeRangeFilter } from './queries';

const manifestCache = new Map<string, { timestamp: number; urls: string[] }>();
const CACHE_TTL_MS = 5000;

export interface ManifestResolution {
  urls: string[];
  totalFiles: number;
  totalBytes: number;
}

/**
 * Resolves the exact subset of Parquet storage proxy URLs covering the queried signal,
 * time window, and optional service filter via POST /api/v1/query/manifest.
 */
export async function resolveStorageUrls(
  signal: 'traces' | 'metrics' | 'logs',
  endpoint: string,
  timeFilter?: TimeRangeFilter,
  service?: string
): Promise<string[]> {
  const cleanEndpoint = endpoint.replace(/\/+$/, '');
  const cacheKey = `${signal}:${cleanEndpoint}:${timeFilter?.preset || 'all'}:${timeFilter?.customStart || ''}:${timeFilter?.customEnd || ''}:${service || ''}`;
  
  const cached = manifestCache.get(cacheKey);
  if (cached && Date.now() - cached.timestamp < CACHE_TTL_MS) {
    return cached.urls;
  }

  try {
    const res = await fetch(`${cleanEndpoint}/api/v1/query/manifest`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        signals: [signal],
        time_preset: timeFilter?.preset || 'all',
        start_time: timeFilter?.customStart ? new Date(timeFilter.customStart).toISOString() : undefined,
        end_time: timeFilter?.customEnd ? new Date(timeFilter.customEnd).toISOString() : undefined,
        services: service && service !== 'ALL' ? [service] : undefined,
        max_files: 500,
      }),
    });

    if (res.ok) {
      const data = await res.json();
      if (data.files && Array.isArray(data.files)) {
        const urls = data.files.map((f: any) => {
          const proxyPath = f.proxy_url.startsWith('/') ? f.proxy_url : `/${f.proxy_url}`;
          return `${cleanEndpoint}${proxyPath}`;
        });
        manifestCache.set(cacheKey, { timestamp: Date.now(), urls });
        return urls;
      }
    }
  } catch (err) {
    console.error(`Failed to resolve manifest for ${signal}:`, err);
  }

  manifestCache.set(cacheKey, { timestamp: Date.now(), urls: [] });
  return [];
}

/**
 * Fetches available services directly from backend GET /api/v1/services.
 */
export async function fetchBackendServices(endpoint: string): Promise<string[]> {
  const cleanEndpoint = endpoint.replace(/\/+$/, '');
  try {
    const res = await fetch(`${cleanEndpoint}/api/v1/services`);
    if (res.ok) {
      const data = await res.json();
      if (Array.isArray(data.services) && data.services.length > 0) {
        return data.services;
      }
    }
  } catch (err) {
    console.warn('Backend services API unreachable:', err);
  }
  return [];
}

export interface PresetItem {
  id: string;
  label: string;
  duration_seconds: number;
  bucket_interval: string;
}

export interface BackendConfig {
  environment?: string;
  version?: string;
  default_preset: string;
  presets: PresetItem[];
}

export type PresetsConfig = BackendConfig;

/**
 * Fetches static application configuration and time presets from GET /api/v1/config.
 */
export async function fetchBackendConfig(endpoint: string): Promise<BackendConfig> {
  const cleanEndpoint = endpoint.replace(/\/+$/, '');
  const res = await fetch(`${cleanEndpoint}/api/v1/config`);
  if (!res.ok) {
    throw new Error(`Failed to fetch backend configuration from ${cleanEndpoint}/api/v1/config (HTTP ${res.status})`);
  }
  const data = await res.json();
  if (!data || !Array.isArray(data.presets)) {
    throw new Error(`Invalid configuration response from ${cleanEndpoint}/api/v1/config: missing presets array`);
  }
  return data;
}

export const fetchBackendPresets = fetchBackendConfig;
