import type { EngineConfig } from '../../api/types';

export interface VTableConfig extends EngineConfig {
  frozen_columns?: number;
  row_height?: number;
  theme?: 'light' | 'dark';
}
