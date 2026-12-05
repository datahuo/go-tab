import { useCallback, useEffect, useRef, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import {
  CheckCircleTwoTone,
  CloudServerOutlined,
  DeleteOutlined,
  EditOutlined,
  PlusOutlined,
  ReloadOutlined,
} from '@ant-design/icons';
import { Alert, Button, Card, InputNumber, Popconfirm, Select, Space, Switch, Table, Tag, Typography, message } from 'antd';
import { api } from '../api/client';
import type { DataSource, DataSourceDriver } from '../api/types';
import { DataSourceFormModal } from '../components/DataSourceFormModal';

interface Props {
  canWrite: boolean;
}

export function DataSourcesPage({ canWrite }: Props) {
  const [searchParams, setSearchParams] = useSearchParams();
  const [drivers, setDrivers] = useState<DataSourceDriver[]>([]);
  const [items, setItems] = useState<DataSource[]>([]);
  const [loading, setLoading] = useState(true);
  const [testingID, setTestingID] = useState<number>();
  const [updatingID, setUpdatingID] = useState<number>();
  const [selectedID, setSelectedID] = useState<number>();
  const [editing, setEditing] = useState<DataSource>();
  const [open, setOpen] = useState(false);
  const closingDeepLink = useRef(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [driverItems, response] = await Promise.all([api.dataSourceDrivers(), api.dataSources()]);
      setDrivers(driverItems);
      setItems(response.items);
    } catch (error) {
      message.error(error instanceof Error ? error.message : '加载数据源失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void load(); }, [load]);

  const showForm = useCallback((source?: DataSource) => {
    setEditing(source);
    setOpen(true);
  }, []);

  useEffect(() => {
    if (loading || open) return;
    if (closingDeepLink.current) {
      if (!searchParams.has('create') && !searchParams.has('ds')) closingDeepLink.current = false;
      return;
    }
    if (searchParams.get('create') === '1') {
      showForm();
      return;
    }
    const id = Number(searchParams.get('ds'));
    if (id > 0) {
      const source = items.find((item) => item.id === id);
      if (source) showForm(source);
    }
  }, [items, loading, open, searchParams, showForm]);

  const closeForm = () => {
    setOpen(false);
    if (searchParams.has('create') || searchParams.has('ds')) {
      closingDeepLink.current = true;
      const next = new URLSearchParams(searchParams);
      next.delete('create');
      next.delete('ds');
      setSearchParams(next, { replace: true });
    }
  };

  const test = async (source: DataSource) => {
    setTestingID(source.id);
    try {
      const result = await api.testDataSource(source.id);
      message.success(`连接成功（${result.latency_ms} ms）`);
    } catch (error) {
      message.error(error instanceof Error ? error.message : '连接测试失败');
    } finally {
      setTestingID(undefined);
    }
  };

  const toggle = async (source: DataSource, enabled: boolean) => {
    setUpdatingID(source.id);
    try {
      const saved = await api.updateDataSource(source.id, {
        name: source.name, description: source.description, driver: source.driver,
        enabled, connection: {},
      });
      setItems((current) => current.map((item) => item.id === saved.id ? saved : item));
      message.success(enabled ? '数据源已启用' : '数据源已停用');
    } catch (error) {
      message.error(error instanceof Error ? error.message : '更新数据源失败');
    } finally {
      setUpdatingID(undefined);
    }
  };

  const remove = async (source: DataSource) => {
    try {
      await api.deleteDataSource(source.id);
      setItems((current) => current.filter((item) => item.id !== source.id));
      setSelectedID(undefined);
      message.success('数据源已删除');
    } catch (error) {
      message.error(error instanceof Error ? error.message : '删除数据源失败');
    }
  };

  const selected = items.find((item) => item.id === selectedID);

  return (
    <main className="datasource-page">
      <div className="datasource-page-inner">
        <div className="form-heading">
          <div>
            <Typography.Title level={2} className="form-title">数据源管理</Typography.Title>
            <Typography.Text type="secondary">结构化维护连接配置；凭据仅保存在服务端。</Typography.Text>
          </div>
          <Space>
            <Button icon={<ReloadOutlined />} onClick={() => void load()}>刷新</Button>
            {canWrite && <Button type="primary" icon={<PlusOutlined />} onClick={() => showForm()}>新建数据源</Button>}
          </Space>
        </div>
        <Alert
          type="info"
          showIcon
          message="凭据安全"
          description="编辑时连接字段留空表示保留原值，密码永不回显；切换驱动必须重新填写连接信息。"
          className="datasource-alert"
        />
        <Space wrap className="driver-catalog">
          {drivers.map((driver) => (
            <Card key={driver.id} size="small" className="driver-card">
              <Space align="start">
                <CloudServerOutlined className="driver-icon" />
                <div>
                  <strong>{driver.name}</strong><div>{driver.description}</div>
                  <Space size={4}><Tag>{driver.id}</Tag><Tag color={driver.supports_catalog ? 'success' : 'default'}>{driver.supports_catalog ? '支持数据目录' : '暂不支持数据目录'}</Tag></Space>
                </div>
              </Space>
            </Card>
          ))}
        </Space>
        <Card className="form-card datasource-table-card">
          {canWrite && selected && (
            <Space wrap className="datasource-toolbar">
              <Typography.Text strong>已选择：{selected.name}</Typography.Text>
              <Button icon={<CheckCircleTwoTone />} loading={testingID === selected.id} onClick={() => void test(selected)}>测试连接</Button>
              <Button icon={<EditOutlined />} onClick={() => showForm(selected)}>编辑</Button>
              <Button loading={updatingID === selected.id} onClick={() => void toggle(selected, !selected.enabled)}>{selected.enabled ? '停用' : '启用'}</Button>
              <Popconfirm title="删除数据源？" description="此操作不会删除外部数据库文件。" okText="删除" cancelText="取消" onConfirm={() => void remove(selected)}>
                <Button danger icon={<DeleteOutlined />}>删除</Button>
              </Popconfirm>
            </Space>
          )}
          <Table<DataSource>
            rowKey="id"
            loading={loading}
            dataSource={items}
            rowSelection={canWrite ? { type: 'radio', selectedRowKeys: selectedID ? [selectedID] : [], onChange: (keys) => setSelectedID(Number(keys[0])) } : undefined}
            scroll={{ x: 900 }}
            pagination={{ pageSize: 10, showSizeChanger: false }}
            columns={[
              { title: '名称', dataIndex: 'name', width: 190, render: (name: string, source) => <Space direction="vertical" size={2}><strong>{name}</strong><Typography.Text type="secondary">{source.description || '暂无说明'}</Typography.Text></Space> },
              { title: '驱动', dataIndex: 'driver', width: 120, render: (id: string) => <Tag>{drivers.find((driver) => driver.id === id)?.name ?? id}</Tag> },
              { title: '数据目录', key: 'catalog', width: 120, render: (_, source) => drivers.find((driver) => driver.id === source.driver)?.supports_catalog ? <Tag color="success">支持</Tag> : <Tag>暂不支持</Tag> },
              { title: '状态', dataIndex: 'enabled', width: 90, render: (enabled: boolean) => enabled ? <Tag color="success">已启用</Tag> : <Tag>已停用</Tag> },
              { title: '更新时间', dataIndex: 'updated_at', width: 190, render: (value: string) => new Date(value).toLocaleString() },
              { title: '操作', key: 'actions', width: 250, render: (_, source) => canWrite ? (
                <Space wrap>
                  <Button size="small" icon={<CheckCircleTwoTone />} loading={testingID === source.id} onClick={() => void test(source)}>测试连接</Button>
                  <Button size="small" onClick={() => showForm(source)}>编辑</Button>
                  <Popconfirm title="删除数据源？" description="此操作不会删除外部数据库文件。" okText="删除" cancelText="取消" onConfirm={() => void remove(source)}>
                    <Button size="small" danger>删除</Button>
                  </Popconfirm>
                </Space>
              ) : '—' },
            ]}
          />
        </Card>
      </div>
      <DataSourceFormModal open={open} source={editing} drivers={drivers} onCancel={closeForm} onSaved={(saved) => {
        closeForm();
        setItems((current) => [saved, ...current.filter((item) => item.id !== saved.id)]);
      }} />
    </main>
  );
}
