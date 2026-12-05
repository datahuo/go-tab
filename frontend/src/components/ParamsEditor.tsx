import { DeleteOutlined, PlusOutlined } from '@ant-design/icons';
import { Button, Input, Select, Space } from 'antd';

export type ParamType = 'string' | 'number' | 'boolean';

export interface ParamRow {
  key: string;
  type: ParamType;
  value: string;
}

interface ParamsEditorProps {
  value: ParamRow[];
  onChange: (params: ParamRow[]) => void;
}

export function ParamsEditor({ value, onChange }: ParamsEditorProps) {
  const update = (index: number, patch: Partial<ParamRow>) => {
    onChange(value.map((param, current) => (current === index ? { ...param, ...patch } : param)));
  };

  return (
    <div className="params-editor">
      <div className="editor-toolbar">
        <div>
          <strong>默认参数</strong>
          <span className="field-hint">SQL 中使用 :参数名 引用</span>
        </div>
        <Button icon={<PlusOutlined />} onClick={() => onChange([...value, { key: '', type: 'string', value: '' }])}>
          添加参数
        </Button>
      </div>
      {value.length === 0 ? <div className="editor-empty">当前 SQL 没有默认参数。</div> : null}
      {value.map((param, index) => (
        <div className="param-row" key={index}>
          <Input
            addonBefore=":"
            placeholder="参数名"
            value={param.key}
            onChange={(event) => update(index, { key: event.target.value })}
          />
          <Select<ParamType>
            value={param.type}
            options={[
              { value: 'string', label: '字符串' },
              { value: 'number', label: '数字' },
              { value: 'boolean', label: '布尔' },
            ]}
            onChange={(type) => update(index, { type })}
          />
          <Input
            placeholder={param.type === 'boolean' ? 'true / false' : '参数值'}
            value={param.value}
            onChange={(event) => update(index, { value: event.target.value })}
          />
          <Button
            type="text"
            danger
            icon={<DeleteOutlined />}
            aria-label="删除参数"
            onClick={() => onChange(value.filter((_, current) => current !== index))}
          />
        </div>
      ))}
      <Space className="editor-note" size={8}>
        <span>只支持标量参数</span>
        <span>预览时可在不保存的情况下临时覆盖</span>
      </Space>
    </div>
  );
}

export function paramsToObject(rows: ParamRow[]): Record<string, string | number | boolean> {
  const result: Record<string, string | number | boolean> = {};
  for (const row of rows) {
    const key = row.key.trim().replace(/^:+/, '');
    if (!key) {
      continue;
    }
    if (Object.hasOwn(result, key)) {
      throw new Error(`参数名 ${key} 重复`);
    }
    if (row.type === 'number') {
      const value = Number(row.value);
      if (!Number.isFinite(value)) {
        throw new Error(`参数 ${key} 必须是数字`);
      }
      result[key] = value;
    } else if (row.type === 'boolean') {
      if (row.value !== 'true' && row.value !== 'false') {
        throw new Error(`参数 ${key} 必须是 true 或 false`);
      }
      result[key] = row.value === 'true';
    } else {
      result[key] = row.value;
    }
  }
  return result;
}

export function objectToParams(params: Record<string, unknown>): ParamRow[] {
  return Object.entries(params).map(([key, value]) => {
    if (typeof value === 'number') {
      return { key, type: 'number', value: String(value) };
    }
    if (typeof value === 'boolean') {
      return { key, type: 'boolean', value: String(value) };
    }
    return { key, type: 'string', value: value == null ? '' : String(value) };
  });
}
