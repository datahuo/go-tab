import type { ComponentType } from 'react';
import type { EngineConfig, EngineID, QueryResult } from '../api/types';

export interface EngineConfigPanelProps {
  value: EngineConfig;
  onChange: (value: EngineConfig) => void;
}

export interface EngineRendererProps {
  config: EngineConfig;
  result: QueryResult;
}

export interface EngineDefinition {
  id: EngineID;
  defaultConfig: () => EngineConfig;
  ConfigPanel: ComponentType<EngineConfigPanelProps>;
  Renderer: ComponentType<EngineRendererProps>;
  Icon: ComponentType<{ className?: string }>;
  color: string;
}
