import { useEffect, useMemo, useState } from 'react';
import { DeleteOutlined, SaveOutlined } from '@ant-design/icons';
import { Button, Card, Col, Form, Input, Popconfirm, Row, Space, Tag, Typography, message } from 'antd';
import type { EngineConfig, EngineInfo, Mount, MountWriteRequest } from '../api/types';
import { api } from '../api/client';
import type { EngineDefinition } from '../engines/types';
import { ColumnEditor } from './ColumnEditor';
import { objectToParams, paramsToObject, ParamsEditor, type ParamRow } from './ParamsEditor';

const { Text, Title } = Typography;

interface CommonValues {
  name: string;
  description: string;
  sql: string;
}

interface MountFormProps {
  mount?: Mount;
  engine: EngineInfo;
  definition: EngineDefinition;
  onSaved: (mount: Mount) => void;
  onDeleted: (id: number) => void;
  onDirtyChange: (dirty: boolean) => void;
  canWrite: boolean;
}

export function MountForm({ mount, engine, definition, onSaved, onDeleted, onDirtyChange, canWrite }: MountFormProps) {
  const [form] = Form.useForm<CommonValues>();
  const [config, setConfig] = useState<EngineConfig>(() => initialConfig(mount, definition));
  const [params, setParams] = useState<ParamRow[]>(() => objectToParams(mount?.params ?? {}));
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const ConfigPanel = definition.ConfigPanel;
  const title = useMemo(() => mount ? `编辑 ${mount.name}` : '新建数据挂载', [mount]);

  useEffect(() => onDirtyChange(dirty), [dirty, onDirtyChange]);

  const markDirty = () => setDirty(true);

  const save = async () => {
    let values: CommonValues;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    for (const column of config.columns) {
      if (!column.field.trim()) {
        message.error('显示列字段不能为空');
        return;
      }
    }
    let scalarParams: Record<string, string | number | boolean>;
    try {
      scalarParams = paramsToObject(params);
    } catch (error) {
      message.error(error instanceof Error ? error.message : '参数格式不正确');
      return;
    }
    const payload: MountWriteRequest = {
      name: values.name.trim(),
      description: values.description?.trim() ?? '',
      engine: engine.id,
      sql: values.sql,
      params: scalarParams,
      config,
    };
    setSaving(true);
    try {
      const saved = mount ? await api.updateMount(mount.id, payload) : await api.createMount(payload);
      message.success(mount ? '数据挂载已更新' : '数据挂载已创建');
      setDirty(false);
      onSaved(saved);
    } catch (error) {
      message.error(error instanceof Error ? error.message : '保存失败');
    } finally {
      setSaving(false);
    }
  };

  const remove = async () => {
    if (!mount) {
      return;
    }
    setSaving(true);
    try {
      await api.deleteMount(mount.id);
      message.success('数据挂载已删除');
      setDirty(false);
      onDeleted(mount.id);
    } catch (error) {
      message.error(error instanceof Error ? error.message : '删除失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <Form<CommonValues>
      form={form}
      layout="vertical"
      initialValues={{
        name: mount?.name ?? '',
        description: mount?.description ?? '',
        sql: mount?.sql ?? "SELECT 1 AS id, '示例数据' AS name",
      }}
      onValuesChange={markDirty}
      disabled={!canWrite}
      requiredMark={false}
    >
      <div className="form-heading">
        <div>
          <Space align="center" size={10}>
            <Title level={4} className="form-title">{title}</Title>
            <Tag color={definition.color} className="engine-tag">{engine.name}</Tag>
            {dirty ? <Tag color="gold">未保存</Tag> : null}
          </Space>
          <Text type="secondary">配置只属于当前引擎，不会携带其他表格组件的兼容键。</Text>
        </div>
        {canWrite && <Space>
          {mount ? (
            <Popconfirm title="删除这个数据挂载？" description="删除后无法恢复。" okText="删除" cancelText="取消" onConfirm={remove}>
              <Button danger icon={<DeleteOutlined />} loading={saving}>删除</Button>
            </Popconfirm>
          ) : null}
          <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={save}>
            {mount ? '保存修改' : '创建挂载'}
          </Button>
        </Space>}
      </div>

      <Card className="form-card" title="基础信息">
        <Row gutter={20}>
          <Col xs={24} md={12}>
            <Form.Item name="name" label="挂载名称" rules={[{ required: true, message: '请输入挂载名称' }, { max: 120, message: '名称不能超过 120 个字符' }]}>
              <Input placeholder="例如：订单列表" maxLength={120} />
            </Form.Item>
          </Col>
          <Col xs={24} md={12}>
            <Form.Item name="description" label="说明">
              <Input placeholder="这个挂载解决什么查询场景" maxLength={2000} />
            </Form.Item>
          </Col>
        </Row>
        <Form.Item name="sql" label="只读查询 SQL" rules={[{ required: true, message: '请输入 SELECT 或 WITH ... SELECT' }]} extra="只允许单条 SELECT 查询；参数使用 :name，预览会自动限制最大返回行数。">
          <Input.TextArea className="sql-editor" autoSize={{ minRows: 8, maxRows: 18 }} spellCheck={false} placeholder="SELECT id, name FROM your_table WHERE status = :status" />
        </Form.Item>
      </Card>

      <Card className="form-card" title="查询参数">
        <ParamsEditor value={params} onChange={(next) => { setParams(next); markDirty(); }} />
      </Card>

      <Card className="form-card engine-card" title={<Space><span>{engine.name} 专属配置</span><Tag>{engine.id}</Tag></Space>}>
        <ConfigPanel value={config} onChange={(next) => { setConfig(next); markDirty(); }} />
      </Card>

      <Card className="form-card" title="列配置">
        <ColumnEditor value={config.columns} onChange={(columns) => { setConfig({ ...config, columns }); markDirty(); }} />
      </Card>
    </Form>
  );
}

function initialConfig(mount: Mount | undefined, definition: EngineDefinition): EngineConfig {
  const defaults = definition.defaultConfig();
  if (!mount) {
    return defaults;
  }
  return { ...defaults, ...mount.config, columns: mount.config.columns ?? [] };
}

