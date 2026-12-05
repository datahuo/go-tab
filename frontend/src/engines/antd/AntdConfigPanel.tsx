import { InputNumber, Radio, Switch } from 'antd';
import type { AntdTableConfig } from './config';
import type { EngineConfigPanelProps } from '../types';

export function AntdConfigPanel({ value, onChange }: EngineConfigPanelProps) {
  const config = value as AntdTableConfig;
  const update = (patch: Partial<AntdTableConfig>) => onChange({ ...config, ...patch });

  return (
    <div className="engine-settings">
      <div className="setting-row">
        <div className="setting-label">
          <strong>每页行数</strong>
          <span>预览表格的客户端分页大小</span>
        </div>
        <InputNumber min={1} max={1000} value={config.page_size ?? 20} onChange={(page_size) => update({ page_size: page_size ?? 20 })} />
      </div>
      <div className="setting-row">
        <div className="setting-label">
          <strong>表格尺寸</strong>
          <span>控制单元格密度</span>
        </div>
        <Radio.Group
          value={config.size ?? 'middle'}
          options={[
            { value: 'small', label: '紧凑' },
            { value: 'middle', label: '默认' },
            { value: 'large', label: '宽松' },
          ]}
          onChange={(event) => update({ size: event.target.value })}
        />
      </div>
      <div className="setting-row">
        <div className="setting-label">
          <strong>边框</strong>
          <span>显示单元格边框</span>
        </div>
        <Switch checked={config.bordered ?? false} onChange={(bordered) => update({ bordered })} />
      </div>
      <div className="setting-row">
        <div className="setting-label">
          <strong>斑马纹</strong>
          <span>交替显示行背景</span>
        </div>
        <Switch checked={config.striped ?? false} onChange={(striped) => update({ striped })} />
      </div>
    </div>
  );
}
