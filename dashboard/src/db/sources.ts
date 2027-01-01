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

export interface UnitScaleStep {
  divisor: number;
  suffix: string;
}

export interface UnitScaleConfig {
  kind: string;
  units: string[];
  unit_multipliers?: Record<string, number>;
  prefix?: string;
  steps: UnitScaleStep[];
}

export interface MetricsDisplayConfig {
  series_colors: string[];
  unit_scales: UnitScaleConfig[];
}

export interface BackendConfig {
  environment?: string;
  version?: string;
  default_preset: string;
  presets: PresetItem[];
  metrics_config?: MetricsDisplayConfig;
}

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
