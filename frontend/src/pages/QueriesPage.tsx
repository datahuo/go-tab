import { useCallback, useEffect, useState } from 'react';
import { CaretRightOutlined, DeleteOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Col, Empty, Form, Input, Popconfirm, Row, Select, Space, Switch, Table, Tag, Typography, message } from 'antd';
import { api } from '../api/client';
import type { DataSource, QueryDefinition, QueryDefinitionWrite, QueryExecutionResult } from '../api/types';

interface Props { canWrite: boolean; canExecute: boolean }
interface FormValues extends Omit<QueryDefinitionWrite, 'param_schema'> { param_schema: string }

export function QueriesPage({ canWrite, canExecute }: Props) {
  const [items, setItems] = useState<QueryDefinition[]>([]);
  const [sources, setSources] = useState<DataSource[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [selected, setSelected] = useState<QueryDefinition>();
  const [editing, setEditing] = useState<QueryDefinition>();
  const [revision, setRevision] = useState(0);
  const [params, setParams] = useState<Record<string, string>>({});
  const [result, setResult] = useState<QueryExecutionResult>();
  const [running, setRunning] = useState(false);
  const [form] = Form.useForm<FormValues>();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [queryItems, sourceItems] = await Promise.all([api.queries(), api.dataSources().catch(() => ({ items: [] as DataSource[] }))]);
      setItems(queryItems.items);
      setSources(sourceItems.items);
    } catch (error) {
      message.error(error instanceof Error ? error.message : '加载查询失败');
    } finally { setLoading(false); }
  }, []);
  useEffect(() => { void load(); }, [load]);

  const create = () => {
    setEditing(undefined);
    form.setFieldsValue({ name: '', description: '', data_source_id: sources[0]?.id, sql: 'SELECT 1 AS id', param_schema: '{}', enabled: true });
    setRevision((value) => value + 1);
  };
  const edit = (query: QueryDefinition) => {
    setEditing(query);
    form.setFieldsValue({ name: query.name, description: query.description, data_source_id: query.data_source_id,
      sql: query.sql, param_schema: JSON.stringify(query.param_schema, null, 2), enabled: query.enabled });
    setRevision((value) => value + 1);
  };
  const save = async () => {
    try {
      const values = await form.validateFields();
      const body: QueryDefinitionWrite = { ...values, name: values.name.trim(), description: values.description?.trim() ?? '', param_schema: JSON.parse(values.param_schema) };
      setSaving(true);
      const saved = editing ? await api.updateQuery(editing.id, body) : await api.createQuery(body);
      message.success('查询定义已保存');
      setItems((current) => [saved, ...current.filter((item) => item.id !== saved.id)]);
      setSelected(saved);
      createAfterSave(saved);
    } catch (error) {
      message.error(error instanceof Error ? error.message : '保存失败');
    } finally { setSaving(false); }
  };
  const createAfterSave = (saved: QueryDefinition) => {
    setEditing(saved);
    form.setFieldsValue({ name: saved.name, description: saved.description, data_source_id: saved.data_source_id,
      sql: saved.sql, param_schema: JSON.stringify(saved.param_schema, null, 2), enabled: saved.enabled });
    setRevision((value) => value + 1);
  };
  const remove = async (query: QueryDefinition) => {
    try {
      await api.deleteQuery(query.id);
      setItems((current) => current.filter((item) => item.id !== query.id));
      if (selected?.id === query.id) setSelected(undefined);
      message.success('查询定义已删除');
    } catch (error) { message.error(error instanceof Error ? error.message : '删除失败'); }
  };
  const run = async () => {
    if (!selected) return;
    const values: Record<string, unknown> = {};
    for (const [name, parameter] of Object.entries(selected.param_schema)) {
      const raw = params[name];
      if (raw === undefined || raw === '') continue;
      if (parameter.type === 'number') {
        const value = Number(raw);
        if (!Number.isFinite(value)) { message.error(`参数 ${name} 必须是有效数字`); return; }
        values[name] = value;
      } else if (parameter.type === 'boolean') {
        values[name] = raw === 'true';
      } else if (parameter.type === 'null') {
        values[name] = null;
      } else {
        values[name] = raw;
      }
    }
    setRunning(true);
    try { setResult(await api.executeQuery(selected.id, values)); }
    catch (error) { setResult(undefined); message.error(error instanceof Error ? error.message : '查询失败'); }
    finally { setRunning(false); }
  };

  return (
    <main className="datasource-page"><div className="datasource-page-inner">
      <div className="form-heading"><div><Typography.Title level={2} className="form-title">持久化查询</Typography.Title><Typography.Text type="secondary">查询绑定已启用的数据源，按声明 schema 校验参数并只读执行。</Typography.Text></div>
        <Space><Button icon={<ReloadOutlined />} onClick={() => void load()}>刷新</Button>{canWrite && <Button type="primary" icon={<PlusOutlined />} onClick={create}>新建查询</Button>}</Space></div>
      <Alert type="info" showIcon message="执行边界" description="单条 SELECT / WITH SELECT、参数绑定、5 秒超时、最多 1000 行；注入、多语句、缺失参数和重复列均会被拒绝。" className="datasource-alert" />
      <Card className="form-card" title="查询定义" loading={loading}>
        <Table<QueryDefinition> rowKey="id" dataSource={items} pagination={{ pageSize: 10 }} scroll={{ x: 760 }}
          columns={[
            { title: '名称', dataIndex: 'name', width: 170, render: (name: string, query) => <Button type="link" onClick={() => { setSelected(query); setResult(undefined); setParams({}); }}>{name}</Button> },
            { title: '数据源', dataIndex: 'data_source_id', width: 130, render: (id: number) => sources.find((source) => source.id === id)?.name ?? `#${id}` },
            { title: '参数', key: 'params', width: 100, render: (_, query) => Object.keys(query.param_schema).length },
            { title: '状态', dataIndex: 'enabled', width: 90, render: (enabled: boolean) => <Tag color={enabled ? 'success' : 'default'}>{enabled ? '已启用' : '已停用'}</Tag> },
            { title: '操作', key: 'actions', width: 180, render: (_, query) => canWrite ? <Space><Button size="small" onClick={() => edit(query)}>编辑</Button><Popconfirm title="删除查询？" onConfirm={() => void remove(query)}><Button size="small" danger icon={<DeleteOutlined />}>删除</Button></Popconfirm></Space> : '—' },
          ]} />
      </Card>
      <Row gutter={20} className="query-workspace">
        {canWrite && <Col xs={24} xl={12}>
          <Card className="form-card" title={editing ? `编辑 ${editing.name}` : '新建查询'} extra={<Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={() => void save()}>保存</Button>}>
            <Form key={revision} form={form} layout="vertical" initialValues={{ enabled: true }}>
              <Form.Item name="name" label="名称" rules={[{ required: true, max: 120 }]}><Input maxLength={120} /></Form.Item>
              <Form.Item name="data_source_id" label="数据源" rules={[{ required: true }]}><Select options={sources.filter((source) => source.enabled || source.id === editing?.data_source_id).map((source) => ({ value: source.id, label: `${source.name}${source.enabled ? '' : '（已停用）'}` }))} /></Form.Item>
              <Form.Item name="sql" label="只读 SQL" rules={[{ required: true }]}><Input.TextArea className="sql-editor" autoSize={{ minRows: 7, maxRows: 16 }} spellCheck={false} /></Form.Item>
              <Form.Item name="param_schema" label="参数 schema（JSON）" rules={[{ required: true }]} extra={'示例：{"limit":{"type":"number","required":false,"default":10}}'}><Input.TextArea className="sql-editor" autoSize={{ minRows: 5, maxRows: 12 }} spellCheck={false} /></Form.Item>
              <Form.Item name="enabled" label="启用" valuePropName="checked"><Switch /></Form.Item>
            </Form>
          </Card>
        </Col>}
        <Col xs={24} xl={canWrite ? 12 : 24}>
          <Card className="form-card" title="执行预览" extra={canExecute ? <Button type="primary" icon={<CaretRightOutlined />} loading={running} disabled={!selected} onClick={() => void run()}>运行</Button> : undefined}>
            {!selected ? <Empty description="从列表选择查询" /> : <>
              <Alert type="info" showIcon message={selected.name} description={`数据源 #${selected.data_source_id} · 返回行数上限 1000`} className="datasource-alert" />
              {Object.entries(selected.param_schema).map(([name, parameter]) => <Form.Item key={name} label={`${name} (${parameter.type}${parameter.required ? '，必填' : ''})`}>
                {parameter.type === 'boolean' ? <Select allowClear value={params[name]} onChange={(value) => setParams((current) => ({ ...current, [name]: value }))} options={[{ value: 'true', label: 'true' }, { value: 'false', label: 'false' }]} /> : <Input value={params[name]} onChange={(event) => setParams((current) => ({ ...current, [name]: event.target.value }))} />}
              </Form.Item>)}
              {result ? <>
                <Space className="query-result-meta"><Tag color={result.truncated ? 'warning' : 'success'}>{result.truncated ? '已截断' : '完整结果'}</Tag><Tag>{result.rows.length} 行</Tag><Tag>{result.columns.length} 列</Tag></Space>
                <Table size="small" rowKey={(_, index) => index ?? 0} scroll={{ x: true }} pagination={{ pageSize: 10, showSizeChanger: false }} dataSource={result.rows}
                  columns={result.columns.map((column) => ({ title: column.title, dataIndex: column.field, key: column.field, ellipsis: true }))} />
              </> : <Empty description="填写参数并运行查询" />}
            </>}
          </Card>
        </Col>
      </Row>
    </div></main>
  );
}
