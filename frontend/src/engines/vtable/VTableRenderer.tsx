import { useEffect, useRef } from 'react';
import * as VTable from '@visactor/vtable';
import type { VTableConfig } from './config';
import { formatValue, resolveColumns } from '../shared';
import type { EngineRendererProps } from '../types';

export function VTableRenderer({ config: rawConfig, result }: EngineRendererProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const config = rawConfig as VTableConfig;

  useEffect(() => {
    if (!containerRef.current) {
      return;
    }
    const columns = resolveColumns(config, result);
    const records = result.rows.map((row) =>
      Object.fromEntries(columns.map((column) => [column.field, formatValue(row[column.field], column.format)])),
    );
    const table = new VTable.ListTable(containerRef.current, {
      records,
      columns: columns.map((column) => ({
        field: column.field,
        title: column.title,
        width: column.width || 160,
        textAlign: column.align,
      })),
      frozenColCount: config.frozen_columns ?? 0,
      defaultRowHeight: config.row_height ?? 36,
      theme: config.theme === 'dark' ? VTable.themes.DARK : VTable.themes.DEFAULT,
      widthMode: 'standard',
      heightMode: 'standard',
      autoFillWidth: true,
    });
    return () => table.release();
  }, [config, result]);

  return <div className="vtable-renderer" ref={containerRef} />;
}
