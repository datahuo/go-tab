import { DeleteOutlined, PlusOutlined } from '@ant-design/icons';
import { Button, Input, InputNumber, Select, Space } from 'antd';
import type { ColumnConfig } from '../api/types';

interface ColumnEditorProps {
  value: ColumnConfig[];
  onChange: (columns: ColumnConfig[]) => void;
}

export function ColumnEditor({ value, onChange }: ColumnEditorProps) {
  const update = (index: number, patch: Partial<ColumnConfig>) => {
    onChange(value.map((column, current) => (current === index ? { ...column, ...patch } : column)));
  };

  return (
    <div className="column-editor">
      <div className="editor-toolbar">
        <div>
          <strong>显示列</strong>
          <span className="field-hint">留空时自动使用查询结果列</span>
        </div>
        <Button icon={<PlusOutlined />} onClick={() => onChange([...value, { field: '', title: '' }])}>
          添加列
        </Button>
      </div>
      <div className="column-editor-head">
        <span>字段</span>
        <span>标题</span>
        <span>宽度</span>
        <span>对齐</span>
        <span>格式</span>
        <span />
      </div>
      {value.length === 0 ? (
        <div className="editor-empty">尚未指定显示列，将直接展示 SQL 查询列。</div>
      ) : null}
      {value.map((column, index) => (
        <div className="column-editor-row" key={index}>
          <Input
            placeholder="例如 id"
            value={column.field}
            onChange={(event) => update(index, { field: event.target.value })}
          />
          <Input
            placeholder="例如 编号"
            value={column.title}
            onChange={(event) => update(index, { title: event.target.value })}
          />
          <InputNumber
            min={0}
            max={2000}
            placeholder="自动"
            value={column.width}
            onChange={(width) => update(index, { width: width ?? undefined })}
          />
          <Select
            value={column.align ?? 'left'}
            options={[
              { value: 'left', label: '左' },
              { value: 'center', label: '中' },
              { value: 'right', label: '右' },
            ]}
            onChange={(align) => update(index, { align })}
          />
          <Select
            value={column.format ?? 'text'}
            options={[
              { value: 'text', label: '文本' },
              { value: 'number', label: '数字' },
              { value: 'currency', label: '金额' },
              { value: 'percent', label: '百分比' },
              { value: 'datetime', label: '日期' },
            ]}
            onChange={(format) => update(index, { format })}
          />
          <Button
            type="text"
            danger
            icon={<DeleteOutlined />}
            aria-label="删除列"
            onClick={() => onChange(value.filter((_, current) => current !== index))}
          />
        </div>
      ))}
      <Space className="editor-note" size={8}>
        <span>共 {value.length} 个配置列</span>
        <span>字段名必须与 SQL 输出列一致</span>
      </Space>
    </div>
  );
}
