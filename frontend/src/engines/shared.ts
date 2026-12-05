import type { ColumnConfig, EngineConfig, QueryResult, ResultColumn } from '../api/types';

export interface DisplayColumn extends ResultColumn {
  width?: number;
  align: 'left' | 'center' | 'right';
  format: NonNullable<ColumnConfig['format']>;
}

export function resolveColumns(config: EngineConfig, result: QueryResult): DisplayColumn[] {
  if (config.columns.length === 0) {
    return result.columns.map((column) => ({
      ...column,
      align: column.type === 'number' ? 'right' : 'left',
      format: column.type === 'number' ? 'number' : 'text',
    }));
  }
  return config.columns.map((column) => {
    const resultColumn = result.columns.find((item) => item.field === column.field);
    return {
      field: column.field,
      title: column.title || column.field,
      type: resultColumn?.type ?? 'text',
      width: column.width,
      align: column.align ?? 'left',
      format: column.format ?? 'text',
    };
  });
}

export function formatValue(value: unknown, format: DisplayColumn['format']): string {
  if (value === null || value === undefined || value === '') {
    return '—';
  }
  if (format === 'text') {
    return String(value);
  }
  const number = Number(value);
  if (!Number.isFinite(number)) {
    return String(value);
  }
  if (format === 'percent') {
    return new Intl.NumberFormat('zh-CN', { style: 'percent', maximumFractionDigits: 2 }).format(number);
  }
  if (format === 'currency') {
    return new Intl.NumberFormat('zh-CN', { style: 'currency', currency: 'CNY' }).format(number);
  }
  if (format === 'datetime') {
    const date = new Date(value as string | number);
    return Number.isNaN(date.getTime()) ? String(value) : date.toLocaleString('zh-CN');
  }
  return new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 6 }).format(number);
}
