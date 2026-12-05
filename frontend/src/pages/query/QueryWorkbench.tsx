import { useCallback, useEffect, useRef, useState } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { CaretRightOutlined, CodeOutlined, DeleteOutlined, EditOutlined, HistoryOutlined, PlusOutlined, SaveOutlined, SearchOutlined, StarFilled, StarOutlined, StopOutlined, ThunderboltOutlined } from '@ant-design/icons';
import { Alert, Button, Drawer, Empty, Form, Spin, Input, Modal, Popconfirm, Select, Space, Table, Tabs, Tag, Typography, message } from 'antd';
import { api } from '../../api/client';
import type { DataSource, QueryDefinitionWrite, QueryDraft, QueryExecutionResult, QueryHistoryItem, QueryRecentItem, QueryTab } from '../../api/types';
import { QueryEditor, type QueryEditorHandle } from './QueryEditor';

interface RuntimeTab extends QueryTab {
  dirty: boolean;
  queryID?: number;
  paramsText?: string;
  result?: QueryExecutionResult;
  error?: string;
  status?: 'idle' | 'running' | 'success' | 'error';
  elapsed?: number;
}

// tab 参数缺失时必须返回 null：Number(null) 为 0，会把「未指定」误判成「显式选中第一个标签」。
function requestedTab(search: URLSearchParams): number | null {
  const raw = search.get('tab');
  if (raw === null || raw.trim() === '') return null;
  const value = Number(raw);
  return Number.isInteger(value) && value >= 0 ? value : null;
}

export function QueryWorkbench() {
  const navigate = useNavigate();
  const location = useLocation();
  const [params, setParams] = useSearchParams();
  const [tabs, setTabs] = useState<RuntimeTab[]>([]);
  const [sources, setSources] = useState<DataSource[]>([]);
  const [loading, setLoading] = useState(true);
  const [activePosition, setActivePosition] = useState(0);
  const [history, setHistory] = useState<QueryHistoryItem[]>([]);
  const [recents, setRecents] = useState<QueryRecentItem[]>([]);
  const [drawer, setDrawer] = useState(false);
  const [saveOpen, setSaveOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm<QueryDefinitionWrite>();
  const editor = useRef<QueryEditorHandle>(null);
  const controllers = useRef(new Map<number, AbortController>());
  const consumedDraft = useRef(false);
  const active = tabs[activePosition];
  const activeSource = sources.find((source) => source.id === active?.data_source_id);

  const loadLibrary = useCallback(async () => {
    const [historyResult, recentResult] = await Promise.all([api.queryHistory(), api.queryRecents()]);
    setHistory(historyResult.items);
    setRecents(recentResult.items);
  }, []);

  useEffect(() => {
    let mounted = true;
    void (async () => {
      try {
        const [sessionResult, sourceResult, , recentResult] = await Promise.all([
          api.querySessions(), api.dataSources().catch(() => ({ items: [] as DataSource[] })),
          api.queryHistory().catch(() => ({ items: [] as QueryHistoryItem[] })), api.queryRecents().catch(() => ({ items: [] as QueryRecentItem[] })),
        ]);
        if (!mounted) return;
        const available = sourceResult.items.filter((source) => source.enabled);
        const restored: RuntimeTab[] = sessionResult.items.map((item) => ({
          ...item, data_source_id: available.some((source) => source.id === item.data_source_id) ? item.data_source_id : available[0]?.id ?? 0,
          dirty: false, status: 'idle',
        }));
        if (!restored.length) restored.push({ id: -Date.now(), title: '查询 1', sql: 'SELECT 1 AS id', data_source_id: available[0]?.id ?? 0, params: {}, favorite_id: 0, position: 0, dirty: false, status: 'idle' });
        setTabs(restored);
        setSources(sourceResult.items);
        setRecents(recentResult.items);
        await loadLibrary();
        const requested = requestedTab(params);
        if (requested !== null && requested < restored.length) setActivePosition(requested);
      } catch (error) {
        message.error(error instanceof Error ? error.message : '加载查询工作台失败');
      } finally { if (mounted) setLoading(false); }
    })();
    return () => { mounted = false; };
  }, [loadLibrary]);

  const updateTab = useCallback((position: number, patch: Partial<RuntimeTab>) => {
    setTabs((current) => current.map((tab, index) => index === position ? { ...tab, ...patch } : tab));
  }, []);

  const selectTab = (position: number) => {
    setActivePosition(position);
    const next = new URLSearchParams(params);
    next.set('tab', String(position));
    setParams(next);
  };

  useEffect(() => {
    const requested = requestedTab(params);
    if (requested !== null && requested < tabs.length) setActivePosition(requested);
  }, [params, tabs.length]);

  useEffect(() => {
    const restoreFromHistory = () => {
      const requested = requestedTab(new URLSearchParams(window.location.search));
      if (requested !== null && requested < tabs.length) setActivePosition(requested);
    };
    window.addEventListener('popstate', restoreFromHistory);
    return () => window.removeEventListener('popstate', restoreFromHistory);
  }, [tabs.length]);

  // 自动保存草稿；不把 SQL 放进 URL 或访问日志。
  const persistTabs = useCallback((items: RuntimeTab[]) => {
    const payload = items.map(({ title, sql, data_source_id, params: values, paramsText, favorite_id, position }) => {
      let normalized = values;
      if (paramsText !== undefined) { try { normalized = parseParams(paramsText); } catch { normalized = values; } }
      return { title, sql, data_source_id, params: normalized, favorite_id, position };
    });
    void api.saveQuerySessions(payload).catch((error: unknown) => message.error(error instanceof Error ? error.message : '保存标签失败'));
  }, []);

  useEffect(() => {
    if (loading) return;
    const timer = window.setTimeout(() => persistTabs(tabs), 500);
    return () => window.clearTimeout(timer);
  }, [tabs, loading, persistTabs]);

  // 标签增删是结构性变更，必须立即落库：否则关闭标签后立刻刷新或离开，防抖保存被取消，标签会「复活」。
  const tabsRef = useRef(tabs);
  tabsRef.current = tabs;
  useEffect(() => {
    if (loading) return;
    persistTabs(tabsRef.current);
  }, [tabs.length, loading, persistTabs]);

  // 看板草稿通过导航 state 传递，消费后立即从历史条目移除。
  useEffect(() => {
    if (loading || !location.state || typeof location.state !== 'object') return;
    const draft = location.state as { queryDraft?: QueryDraft };
    if (!draft.queryDraft || consumedDraft.current) return;
    consumedDraft.current = true;
    const value = draft.queryDraft;
    const id = -Date.now();
    const tab: RuntimeTab = { id, title: value.title || '看板草稿', sql: value.sql || 'SELECT 1 AS id', data_source_id: value.data_source_id || sources[0]?.id || 0,
      params: value.params ?? {}, favorite_id: 0, queryID: value.query_id, position: tabs.length, dirty: true, status: 'idle', result: undefined };
    setTabs((current) => [...current, tab]);
    setActivePosition(tabs.length);
    // 清除导航 state 的同时必须把新标签写进 ?tab=，否则 URL 同步 effect 会把焦点拉回旧标签。
    const next = new URLSearchParams(params);
    next.set('tab', String(tabs.length));
    navigate({ pathname: location.pathname, search: `?${next.toString()}` }, { replace: true, state: null });
    if (value.query_id && !value.sql) {
      void api.queryDefinition(value.query_id).then((query) => {
        setTabs((current) => current.map((item) => item.id === id ? { ...item, sql: query.sql, data_source_id: query.data_source_id, dirty: true } : item));
      }).catch((error: unknown) => message.error(error instanceof Error ? error.message : '读取看板绑定查询失败'));
    }
    message.success('看板草稿已转入查询工作台');
  }, [loading, location.state, location.pathname, navigate, params, sources, tabs.length]);

  const addTab = () => {
    if (tabs.length >= 20) { message.warning('最多同时打开 20 个标签'); return; }
    const position = tabs.length;
    setTabs((current) => [...current, { id: -Date.now(), title: `查询 ${position + 1}`, sql: 'SELECT 1 AS id', data_source_id: active?.data_source_id || sources[0]?.id || 0,
      params: {}, favorite_id: 0, position, dirty: true, status: 'idle' }]);
    selectTab(position);
    window.setTimeout(() => editor.current?.focus(), 0);
  };

  const closeTab = (position: number) => {
    const target = tabs[position];
    const remove = () => {
      controllers.current.get(target.id)?.abort();
      const next = tabs.filter((_, index) => index !== position).map((tab, index) => ({ ...tab, position: index, dirty: tab.dirty || index >= position }));
      if (!next.length) {
        next.push({ id: -Date.now(), title: '查询 1', sql: 'SELECT 1 AS id', data_source_id: sources[0]?.id || 0, params: {}, favorite_id: 0, position: 0, dirty: true, status: 'idle' });
      }
      setTabs(next);
      const nextActive = Math.max(0, activePosition > position ? activePosition - 1 : Math.min(activePosition, next.length - 1));
      setActivePosition(nextActive);
      const query = new URLSearchParams(params); query.set('tab', String(nextActive)); setParams(query, { replace: true });
    };
    if (target.dirty) Modal.confirm({ title: '关闭未保存标签？', content: '该标签的 SQL 和参数尚未保存。', okText: '关闭', cancelText: '取消', onOk: remove });
    else remove();
  };

  const parseParams = (raw: string) => {
    const value: unknown = raw.trim() ? JSON.parse(raw) : {};
    if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('参数必须是 JSON 对象');
    return value as Record<string, unknown>;
  };

  const run = async () => {
    if (!active) return;
    if (!active.data_source_id) { message.error('请选择数据源'); return; }
    let values: Record<string, unknown>;
    try { values = parseParams(active.paramsText || JSON.stringify(active.params, null, 2)); }
    catch (error) { updateTab(activePosition, { error: error instanceof Error ? error.message : '参数 JSON 无效', status: 'error' }); return; }
    controllers.current.get(active.id)?.abort();
    const controller = new AbortController();
    controllers.current.set(active.id, controller);
    const started = performance.now();
    updateTab(activePosition, { status: 'running', error: undefined, dirty: true, params: values });
    try {
      const response = await api.executeTemporaryQuery({ title: active.title, sql: active.sql, data_source_id: active.data_source_id, params: values, query_id: active.queryID, signal: controller.signal });
      if (controller.signal.aborted) return;
      updateTab(activePosition, { result: response.result, status: 'success', dirty: false, elapsed: Math.round(performance.now() - started) });
      setHistory((current) => [response.history, ...current].slice(0, 200));
      setRecents((current) => [response.recent, ...current].slice(0, 20));
    } catch (error) {
      if (controller.signal.aborted) { updateTab(activePosition, { status: 'idle' }); return; }
      updateTab(activePosition, { status: 'error', error: error instanceof Error ? error.message : '查询失败', result: undefined });
    } finally { controllers.current.delete(active.id); }
  };

  const stop = () => { if (active) controllers.current.get(active.id)?.abort(); };

  const favorite = async () => {
    if (!active) return;
    try {
      let values: Record<string, unknown>;
      try { values = parseParams(active.paramsText || JSON.stringify(active.params, null, 2)); } catch { values = {}; }
      const item = await api.favoriteQuery({ title: active.title, sql: active.sql, data_source_id: active.data_source_id, params: values, query_id: active.queryID });
      updateTab(activePosition, { favorite_id: item.id, dirty: false });
      setHistory((current) => [item, ...current]);
      message.success('已收藏当前查询');
    } catch (error) { message.error(error instanceof Error ? error.message : '收藏失败'); }
  };

  const openItem = (item: QueryHistoryItem | QueryRecentItem) => {
    if (tabs.length >= 20) { message.warning('最多同时打开 20 个标签'); return; }
    const id = -Date.now();
    const tab: RuntimeTab = { id, title: item.title, sql: item.sql, data_source_id: item.data_source_id, params: item.params, favorite_id: 'kind' in item && item.kind === 'favorite' ? item.id : 0,
      position: tabs.length, dirty: false, status: 'idle' };
    setTabs((current) => [...current, tab]); selectTab(tabs.length); setDrawer(false);
  };

  const saveDefinition = async () => {
    if (!active) return;
    try {
      const values = await form.validateFields();
      values.param_schema = typeof values.param_schema === 'string' ? JSON.parse(values.param_schema) : values.param_schema;
      setSaving(true);
      await api.createQuery(values);
      message.success('已保存为持久化查询'); setSaveOpen(false); updateTab(activePosition, { dirty: false });
    } catch (error) { if (error instanceof Error) message.error(error.message); }
    finally { setSaving(false); }
  };

  const openSave = () => {
    if (!active) return;
    form.setFieldsValue({ name: active.title, description: '', data_source_id: active.data_source_id, sql: active.sql, param_schema: {}, enabled: true });
    setSaveOpen(true);
  };

  return <main className="query-workbench">
    <div className="query-workbench-heading">
      <div><Typography.Title level={2} className="form-title">查询工作台</Typography.Title><Typography.Text type="secondary">临时只读分析 · 标签自动保存 · 历史与收藏按用户隔离</Typography.Text></div>
      <Space wrap><Button icon={<HistoryOutlined />} onClick={() => setDrawer(true)}>历史与收藏</Button><Button icon={<PlusOutlined />} onClick={addTab}>新标签</Button></Space>
    </div>
    <Alert type="info" showIcon message="执行边界" description="单条 SELECT / WITH SELECT、参数绑定、5 秒超时、最多 1000 行；Ctrl/⌘+Enter 运行，Ctrl/⌘+Shift+F 格式化。" className="datasource-alert" />
    <Tabs className="query-tabs" type="editable-card" activeKey={String(activePosition)} onChange={(key) => selectTab(Number(key))}
      onEdit={(key, action) => { if (action === 'remove') closeTab(Number(key)); else addTab(); }}
      items={tabs.map((tab, index) => ({ key: String(index), label: <span>{tab.favorite_id > 0 && <StarFilled className="query-favorite-star" />}{tab.title}{tab.dirty && <i className="query-dirty-dot" />}</span>, children: null }))} />
    {active ? <section className="query-panel">
      <div className="query-toolbar">
        <Input aria-label="标签标题" value={active.title} onChange={(event) => updateTab(activePosition, { title: event.target.value, dirty: true })} style={{ width: 180 }} />
        <Select aria-label="数据源" style={{ minWidth: 200 }} value={active.data_source_id || undefined} placeholder="选择数据源"
          options={sources.filter((source) => source.enabled).map((source) => ({ value: source.id, label: `${source.name} · ${source.driver}` }))}
          onChange={(value) => updateTab(activePosition, { data_source_id: value, dirty: true, result: undefined, status: 'idle', error: undefined })} />
        <Space wrap>
          <Button icon={<CodeOutlined />} onClick={() => editor.current?.format()}>格式化</Button>
          <Button icon={<SearchOutlined />} onClick={() => editor.current?.search()}>搜索</Button>
          <Button icon={active.favorite_id ? <StarFilled /> : <StarOutlined />} onClick={() => void favorite()}>收藏</Button>
          <Button icon={<SaveOutlined />} onClick={openSave}>保存为查询</Button>
          {active.status === 'running' ? <Button danger icon={<StopOutlined />} onClick={stop}>停止</Button> : <Button type="primary" icon={<CaretRightOutlined />} onClick={() => void run()}>运行</Button>}
        </Space>
      </div>
      <div className="query-editor-shell">
        <QueryEditor ref={editor} value={active.sql} onChange={(sql) => updateTab(activePosition, { sql, dirty: true })} onRun={() => void run()} dialect={activeSource?.driver === 'mysql' ? 'mysql' : 'sqlite'} />
      </div>
      <div className="query-params"><Typography.Text strong>参数 JSON</Typography.Text><Input.TextArea aria-label="参数 JSON" className="sql-editor" autoSize={{ minRows: 2, maxRows: 5 }} spellCheck={false}
        value={active.paramsText ?? JSON.stringify(active.params, null, 2)} onChange={(event) => updateTab(activePosition, { paramsText: event.target.value, dirty: true })} placeholder="{}" /></div>
      {active.error && <Alert type="error" showIcon message="执行失败" description={active.error} className="query-status" />}
      <div className="query-result-heading"><Space wrap><Typography.Text strong>结果</Typography.Text>
        {active.status === 'running' && <Tag color="processing">执行中</Tag>}
        {active.result && <><Tag color={active.result.truncated ? 'warning' : 'success'}>{active.result.truncated ? '已截断' : '完整结果'}</Tag><Tag>{active.result.rows.length} 行</Tag><Tag>{active.result.columns.length} 列</Tag></>}
        {active.elapsed !== undefined && <Tag icon={<ThunderboltOutlined />}>{active.elapsed} ms</Tag>}
        {activeSource && <Typography.Text type="secondary">{activeSource.name}</Typography.Text>}
      </Space></div>
      <div className="query-result-table">{active.result ? <Table size="small" rowKey={(_, index) => index ?? 0} dataSource={active.result.rows} scroll={{ x: true }} pagination={{ pageSize: 10, showSizeChanger: false }}
        columns={active.result.columns.map((column) => ({ title: column.title, dataIndex: column.field, key: column.field, ellipsis: true }))} /> : <Empty description={active.status === 'running' ? '正在执行只读查询' : '运行查询后在此显示结果'} />}</div>
    </section> : <Spin spinning={loading}><Empty description="暂无查询标签" /></Spin>}
    <Drawer title="历史、收藏与最近执行" open={drawer} onClose={() => setDrawer(false)} width={720}
      extra={<Button icon={<DeleteOutlined />} danger onClick={() => { Modal.confirm({ title: '清空执行历史？', content: '收藏不会被删除。', onOk: async () => { await api.clearQueryHistory(); setHistory((current) => current.filter((item) => item.kind === 'favorite')); } }); }}>清空历史</Button>}>
      <Typography.Title level={4}>收藏</Typography.Title>
      <Table rowKey="id" size="small" dataSource={history.filter((item) => item.kind === 'favorite')} pagination={{ pageSize: 5, hideOnSinglePage: true }}
        columns={[{ title: '名称', dataIndex: 'title' }, { title: '操作', key: 'action', render: (_, item) => <Space><Button size="small" onClick={() => openItem(item)}>打开</Button><Popconfirm title="删除收藏？" onConfirm={async () => { await api.deleteQueryHistory(item.id); setHistory((current) => current.filter((value) => value.id !== item.id)); }}><Button size="small" danger>删除</Button></Popconfirm></Space> }]} />
      <Typography.Title level={4}>执行历史</Typography.Title>
      <Table rowKey="id" size="small" dataSource={history.filter((item) => item.kind === 'history')} pagination={{ pageSize: 5 }}
        columns={[{ title: '名称', dataIndex: 'title' }, { title: '执行时间', dataIndex: 'executed_at', render: (value: string) => new Date(value).toLocaleString() }, { title: '操作', key: 'action', render: (_, item) => <Space><Button size="small" onClick={() => openItem(item)}>打开</Button><Button size="small" danger icon={<DeleteOutlined />} onClick={async () => { await api.deleteQueryHistory(item.id); setHistory((current) => current.filter((value) => value.id !== item.id)); }} /></Space> }]} />
      <Typography.Title level={4}>最近执行</Typography.Title>
      <Table rowKey="id" size="small" dataSource={recents} pagination={{ pageSize: 5, hideOnSinglePage: true }}
        columns={[{ title: '名称', dataIndex: 'title' }, { title: '数据源', dataIndex: 'data_source_id', render: (id: number) => sources.find((source) => source.id === id)?.name ?? `#${id}` }, { title: '操作', key: 'action', render: (_, item) => <Button size="small" onClick={() => openItem(item)}>重新打开</Button> }]} />
    </Drawer>
    <Modal title="保存为持久化查询" open={saveOpen} onCancel={() => setSaveOpen(false)} onOk={() => void saveDefinition()} confirmLoading={saving} destroyOnHidden>
      <Form form={form} layout="vertical" initialValues={{ enabled: true }}>
        <Form.Item name="name" label="名称" rules={[{ required: true, max: 120 }]}><Input maxLength={120} /></Form.Item>
        <Form.Item name="description" label="说明"><Input.TextArea maxLength={2000} /></Form.Item>
        <Form.Item name="data_source_id" label="数据源" rules={[{ required: true }]}><Select disabled options={sources.map((source) => ({ value: source.id, label: source.name }))} /></Form.Item>
        <Form.Item name="sql" label="只读 SQL" rules={[{ required: true }]}><Input.TextArea className="sql-editor" autoSize={{ minRows: 7, maxRows: 16 }} spellCheck={false} /></Form.Item>
        <Form.Item name="param_schema" label="参数 schema（JSON）"><Input.TextArea className="sql-editor" defaultValue="{}" onChange={(event) => form.setFieldValue('param_schema', event.target.value)} /></Form.Item>
      </Form>
    </Modal>
  </main>;
}
