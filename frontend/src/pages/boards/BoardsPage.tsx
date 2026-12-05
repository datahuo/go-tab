import { useCallback, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { DashboardOutlined, ReloadOutlined, TableOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Empty, List, Space, Statistic, Table, Tag, Typography, message } from 'antd';
import { ApiError, api } from '../../api/client';
import type { BoardManifest, BoardWidget, QueryExecutionResult } from '../../api/types';

interface WidgetState {
  loading: boolean;
  result?: QueryExecutionResult;
  error?: string;
}

function displayValue(value: unknown): string {
  if (value === null || value === undefined) return '—';
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value);
}

function WidgetResult({ widget, state }: { widget: BoardWidget; state: WidgetState }) {
  if (state.loading) return <div className="board-widget-loading">正在执行内容查询…</div>;
  if (state.error) return <Alert type="error" showIcon message="组件执行失败" description={state.error} />;
  if (!state.result) return <Empty description="暂无数据" />;
  const { result } = state;
  if (widget.type === 'metric') {
    const firstColumn = result.columns[0];
    const value = firstColumn ? result.rows[0]?.[firstColumn.field] : undefined;
    return <div className="board-metric">
      <Statistic title={firstColumn?.title ?? widget.title} value={typeof value === 'number' ? value : displayValue(value)} />
      <Space wrap><Tag>{result.rows.length} 行</Tag><Tag color={result.truncated ? 'warning' : 'success'}>{result.truncated ? '已截断' : '完整结果'}</Tag></Space>
    </div>;
  }
  return <div className="board-table-wrap">
    <Space className="board-result-meta" wrap><Tag>{result.rows.length} 行</Tag><Tag color={result.truncated ? 'warning' : 'success'}>{result.truncated ? '已截断' : '完整结果'}</Tag></Space>
    <Table size="small" rowKey={(_, index) => index ?? 0} dataSource={result.rows} scroll={{ x: true }} pagination={{ pageSize: 10, showSizeChanger: false }}
      columns={result.columns.map((column) => ({ title: column.title, dataIndex: column.field, key: column.field, ellipsis: true, render: displayValue }))} />
  </div>;
}

export function BoardsPage() {
  const navigate = useNavigate();
  const [items, setItems] = useState<BoardManifest[]>([]);
  const [selectedID, setSelectedID] = useState('');
  const [loading, setLoading] = useState(true);
  const [widgets, setWidgets] = useState<Record<string, WidgetState>>({});

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const response = await api.boards();
      setItems(response.items);
      setSelectedID((current) => response.items.some((item) => item.id === current) ? current : response.items[0]?.id ?? '');
    } catch (error) {
      message.error(error instanceof Error ? error.message : '加载看板失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void load(); }, [load]);

  const execute = useCallback(async (board: BoardManifest) => {
    const pending: Record<string, WidgetState> = {};
    for (const widget of board.widgets) pending[widget.id] = { loading: true };
    setWidgets(pending);
    await Promise.all(board.widgets.map(async (widget) => {
      try {
        const result = await api.executeBoardWidget(board.id, widget.id, widget.binding.params);
        setWidgets((current) => ({ ...current, [widget.id]: { loading: false, result } }));
      } catch (error) {
        const detail = error instanceof Error ? error.message : '内容查询执行失败';
        const notInstalled = error instanceof ApiError && error.code === 'not_found';
        setWidgets((current) => ({ ...current, [widget.id]: { loading: false, error: notInstalled ? '内容包尚未安装或绑定查询不存在，请由管理员执行 migrate-content。' : detail } }));
      }
    }));
  }, []);

  useEffect(() => {
    const selected = items.find((item) => item.id === selectedID);
    if (selected) void execute(selected);
  }, [execute, items, selectedID]);

  const openDraft = async (board: BoardManifest, widget: BoardWidget) => {
    try {
      const draft = await api.boardWidgetDraft(board.id, widget.id);
      navigate('/query', { state: { queryDraft: draft } });
    } catch (error) { message.error(error instanceof Error ? error.message : '打开工作台草稿失败'); }
  };

  const selected = items.find((item) => item.id === selectedID);
  return <main className="datasource-page"><div className="datasource-page-inner board-page">
    <div className="form-heading"><div><Typography.Title level={2} className="form-title">看板</Typography.Title><Typography.Text type="secondary">核心页面只消费 manifest API；布局、组件绑定和 SQL 均由内容包提供。</Typography.Text></div>
      <Button icon={<ReloadOutlined />} loading={loading} onClick={() => void load()}>刷新</Button></div>
    <Alert type="info" showIcon message="内容包边界" description="看板列表可独立读取；每个组件仍须通过绑定查询的资源级 query.execute 权限。演示数值 9999 表示哨兵数据。" className="datasource-alert" />
    {loading ? <div className="page-loading"><Button loading>正在加载看板</Button></div> : items.length === 0 ? <Card><Empty description="当前账号没有可访问的看板" /></Card> : <div className="board-layout">
      <Card className="board-catalog" title="看板目录" loading={loading}>
        <List dataSource={items} renderItem={(item) => <List.Item className={`board-catalog-item ${item.id === selectedID ? 'active' : ''}`} onClick={() => setSelectedID(item.id)}>
          <Space align="start" size={12}><span className="board-catalog-icon"><DashboardOutlined /></span><div><strong>{item.name}</strong><div className="board-catalog-description">{item.description}</div><Space size={6} wrap><Tag>v{item.version}</Tag><Tag>{item.widgets.length} 个组件</Tag></Space></div></Space>
        </List.Item>} />
      </Card>
      {selected && <section className="board-content" aria-label={selected.name}>
        <div className="board-heading"><div><Typography.Title level={3}>{selected.name}</Typography.Title><Typography.Text type="secondary">{selected.description}</Typography.Text></div>
          <Button icon={<ReloadOutlined />} onClick={() => void execute(selected)}>重新执行</Button></div>
        <div className="board-widgets">{selected.widgets.map((widget) => <Card key={widget.id} className={`board-widget board-widget-${widget.type}`}
          title={<Space><span>{widget.type === 'metric' ? <DashboardOutlined /> : <TableOutlined />}</span><span>{widget.title}</span></Space>} extra={<Tag>{widget.type}</Tag>}>
          {widget.description && <Typography.Text type="secondary" className="board-widget-description">{widget.description}</Typography.Text>}
          <WidgetResult widget={widget} state={widgets[widget.id] ?? { loading: true }} />
          <Button className="board-draft-button" onClick={() => void openDraft(selected, widget)}>在工作台打开</Button>
        </Card>)}</div>
      </section>}
    </div>}
  </div></main>;
}
