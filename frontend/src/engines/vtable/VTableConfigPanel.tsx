import { InputNumber, Radio } from 'antd';
import type { VTableConfig } from './config';
import type { EngineConfigPanelProps } from '../types';

export function VTableConfigPanel({ value, onChange }: EngineConfigPanelProps) {
  const config = value as VTableConfig;
  const update = (patch: Partial<VTableConfig>) => onChange({ ...config, ...patch });

  return (
    <div className="engine-settings">
      <div className="setting-row">
        <div className="setting-label">
          <strong>冻结列数</strong>
          <span>横向滚动时保留左侧列</span>
        </div>
        <InputNumber min={0} max={config.columns.length || 100} value={config.frozen_columns ?? 0} onChange={(frozen_columns) => update({ frozen_columns: frozen_columns ?? 0 })} />
      </div>
      <div className="setting-row">
        <div className="setting-label">
          <strong>数据行高</strong>
          <span>VTable 行像素高度</span>
        </div>
        <InputNumber min={24} max={120} value={config.row_height ?? 36} onChange={(row_height) => update({ row_height: row_height ?? 36 })} />
      </div>
      <div className="setting-row">
        <div className="setting-label">
          <strong>表格主题</strong>
          <span>仅作用于 VTable 画布</span>
        </div>
        <Radio.Group
          value={config.theme ?? 'light'}
          options={[
            { value: 'light', label: '浅色' },
            { value: 'dark', label: '深色' },
          ]}
          onChange={(event) => update({ theme: event.target.value })}
        />
      </div>
    </div>
  );
}
