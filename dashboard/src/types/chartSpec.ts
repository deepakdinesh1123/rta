export type MarkType = 'barX' | 'barY' | 'line' | 'area' | 'rectY' | 'raster' | 'dot';

export interface UserChartSpec {
  id: string;
  title: string;
  description?: string;
  table: 'traces' | 'metrics';
  markType: MarkType;
  channels: {
    x?: string;
    x1?: string;
    x2?: string;
    y?: string;
    fill?: string;
    stroke?: string;
    opacity?: number;
  };
  binning?: {
    field: string;
    steps?: number;
  };
  filterSelection?: string;
  options?: {
    height?: number;
    width?: number;
    grid?: boolean;
    xScale?: 'linear' | 'log' | 'time';
    yScale?: 'linear' | 'log';
  };
}

