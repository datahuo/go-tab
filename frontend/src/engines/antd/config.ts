import type { EngineConfig } from '../../api/types';

export interface AntdTableConfig extends EngineConfig {
  page_size?: number;
  bordered?: boolean;
  striped?: boolean;
  size?: 'small' | 'middle' | 'large';
}
