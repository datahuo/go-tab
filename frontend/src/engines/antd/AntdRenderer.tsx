import { Table } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import type { AntdTableConfig } from './config';
import { formatValue, resolveColumns } from '../shared';
import type { EngineRendererProps } from '../types';

export function AntdRenderer({ config: rawConfig, result }: EngineRendererProps) {
  const config = rawConfig as AntdTableConfig;
  const columns: ColumnsType<Record<string, unknown>> = resolveColumns(config, result).map((column) => ({
    title: column.title,
    dataIndex: column.field,
    key: column.field,
    width: column.width,
    align: column.align,
    render: (value: unknown) => formatValue(value, column.format),
  }));

  return (
    <Table<Record<string, unknown>>
      className={config.striped ? 'mount-table-striped' : undefined}
      columns={columns}
      dataSource={result.rows}
      rowKey={(_, index) => index ?? 0}
      rowClassName={(_, index) => (index !== undefined && index % 2 === 1 ? 'mount-row-striped' : '')}
      bordered={config.bordered ?? false}
      size={config.size ?? 'middle'}
      pagination={{ pageSize: config.page_size ?? 20, showSizeChanger: false, hideOnSinglePage: true }}
      scroll={{ x: 'max-content' }}
      locale={{ emptyText: '查询成功，但没有返回数据' }}
    />
  );
}
