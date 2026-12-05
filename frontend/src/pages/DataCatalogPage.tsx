import { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { ApartmentOutlined, PlusOutlined, ReloadOutlined, TableOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Descriptions, Empty, Input, List, Space, Table, Tag, Typography, message } from 'antd';
import { api, ApiError } from '../api/client';
import type { CatalogObject, CatalogObjectSummary, CatalogTree, DataSource, DataSourceDriver } from '../api/types';
import { DataSourceFormModal } from '../components/DataSourceFormModal';

interface Props { canWrite: boolean }

export function DataCatalogPage({ canWrite }: Props) {
  const [params, setParams] = useSearchParams();
  const [drivers, setDrivers] = useState<DataSourceDriver[]>([]);
  const [sources, setSources] = useState<DataSource[]>([]);
  const [tree, setTree] = useState<CatalogTree>();
  const [items, setItems] = useState<CatalogObjectSummary[]>([]);
  const [object, setObject] = useState<CatalogObject>();
  const [filter, setFilter] = useState('');
  const [loading, setLoading] = useState(false);
  const [objectLoading, setObjectLoading] = useState(false);
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<DataSource>();
  const [revision, setRevision] = useState(0);
  const sourceID = Number(params.get('ds')) || 0;
  const schema = params.get('node') ?? '';
  const objectName = params.get('object') ?? '';
  const objectType = params.get('type') ?? 'table';
  const selectedSchema = tree?.schemas.find((item) => item.name === schema);
  const expanded = params.get('expand') !== '0';

  const update = (changes: Record<string, string | null>) => {
    const next = new URLSearchParams(params);
    Object.entries(changes).forEach(([key, value]) => value ? next.set(key, value) : next.delete(key));
    setParams(next, { replace: true });
  };

  const loadSources = useCallback(async () => {
    try {
      const [driverItems, response] = await Promise.all([api.dataSourceDrivers(), api.dataSources()]);
      setDrivers(driverItems);
      setSources(response.items);
    } catch (error) {
      message.error(error instanceof Error ? error.message : '加载数据源失败');
    }
  }, []);

  useEffect(() => { void loadSources(); }, [loadSources, revision]);

  const paramsKey = params.toString();
  useEffect(() => {
    let active = true;
    const current = new URLSearchParams(paramsKey);
    const id = Number(current.get('ds')) || 0;
    setTree(undefined); setItems([]); setObject(undefined);
    if (!id) return;
    if (sources.length && !sources.some((source) => source.id === id)) {
      const cleaned = new URLSearchParams(current);
      cleaned.delete('ds'); cleaned.delete('node'); cleaned.delete('object'); cleaned.delete('type');
      setParams(cleaned, { replace: true });
      return;
    }
    setLoading(true); setObjectLoading(false);
    void (async () => {
      try {
        const result = await api.catalogTree(id);
        if (!active) return;
        setTree(result);
        const requested = current.get('node');
        const target = result.schemas.some((item) => item.name === requested) ? requested : result.schemas[0]?.name;
        const validObject = result.schemas.find((item) => item.name === target)?.objects.some((item) => item.name === current.get('object') && item.type === current.get('type'));
        const next = new URLSearchParams(current);
        next.set('ds', String(id));
        if (target) next.set('node', target); else next.delete('node');
        if (validObject && target) { next.set('object', current.get('object')!); next.set('type', current.get('type')!); }
        else { next.delete('object'); next.delete('type'); }
        if (next.toString() !== paramsKey) setParams(next, { replace: true });
        if (target) {
          const tables = await api.catalogTables(id, target);
          if (!active) return;
          setItems(tables.items);
          if (validObject) {
            setObjectLoading(true);
            try {
              const detail = await api.catalogObject(id, target, current.get('object')!, current.get('type')!);
              if (active) setObject(detail);
            } catch (error) {
              if (!active) return;
              setObject(undefined);
              if (error instanceof ApiError && error.status === 404) {
                const cleaned = new URLSearchParams(paramsKey);
                cleaned.delete('object'); cleaned.delete('type');
                setParams(cleaned, { replace: true });
                message.warning('目录对象已不存在，已清除失效选择');
              } else message.error(error instanceof Error ? error.message : '读取对象结构失败');
            } finally { if (active) setObjectLoading(false); }
          }
        }
      } catch (error) {
        if (!active) return;
        if (error instanceof ApiError && error.status === 403) {
          const cleaned = new URLSearchParams(current);
          cleaned.delete('ds'); cleaned.delete('node'); cleaned.delete('object'); cleaned.delete('type');
          setParams(cleaned, { replace: true });
        }
        message.error(error instanceof Error ? error.message : '读取目录失败');
      } finally { if (active) setLoading(false); }
    })();
    return () => { active = false; };
  }, [paramsKey, sourceID, sources.length, revision, setParams]);

  const selectObject = (item: CatalogObjectSummary) => update({ object: item.name, type: item.type });
  const visible = items.filter((item) => item.name.toLowerCase().includes(filter.toLowerCase()));
  const enabledSources = sources.filter((source) => source.enabled);

  return (
    <main className="datasource-page"><div className="datasource-page-inner">
      <div className="form-heading"><div>
        <Typography.Title level={2} className="form-title">数据目录</Typography.Title>
        <Typography.Text type="secondary">只读浏览数据结构，不返回连接配置或业务数据。</Typography.Text>
      </div><Space wrap>
        <Button icon={<ReloadOutlined />} onClick={() => setRevision((value) => value + 1)}>刷新</Button>
        {canWrite && <Button type="primary" icon={<PlusOutlined />} onClick={() => { setEditing(undefined); setFormOpen(true); }}>新建数据源</Button>}
      </Space></div>
      <Card size="small" className="form-card catalog-source-bar">
        <Space wrap>
          <Typography.Text strong>数据源</Typography.Text>
          <Input.Search style={{ width: 280 }} placeholder="搜索已启用的数据源" onSearch={(value) => {
            const source = enabledSources.find((item) => item.name.toLowerCase().includes(value.toLowerCase()));
            if (source) update({ ds: String(source.id), node: null, object: null, type: null });
            else message.info('没有匹配的已启用数据源');
          }} enterButton="定位" />
          <Space wrap>{enabledSources.map((source) => <Button key={source.id} type={source.id === sourceID ? 'primary' : 'default'} onClick={() => update({ ds: String(source.id), node: null, object: null, type: null })}>{source.name}</Button>)}</Space>
        </Space>
      </Card>
      {!sourceID && <Alert type="info" showIcon message="请选择数据源" description="目录仅展示当前账号有权读取且已启用的数据源。" />}
      {tree && <Descriptions size="small" column={{ xs: 1, sm: 3 }} className="catalog-summary" items={[
        { key: 'name', label: '当前数据源', children: tree.name },
        { key: 'driver', label: '驱动', children: tree.driver },
        { key: 'count', label: 'Schema / 对象', children: `${tree.schemas.length} / ${tree.schemas.reduce((sum, item) => sum + item.objects.length, 0)}` },
      ]} />}
      <div className="catalog-layout">
        <Card title={<Space><ApartmentOutlined />Schema</Space>} size="small" className="catalog-tree" loading={loading}>
          {tree?.schemas.length ? tree.schemas.map((item) => <Button block key={item.name} type={item.name === schema ? 'primary' : 'text'}
            icon={<ApartmentOutlined />} onClick={() => update({ node: item.name, object: null, type: null })}>
            {item.name}（{item.objects.length}）
          </Button>) : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={sourceID ? '暂无 Schema' : '尚未选择数据源'} />}
        </Card>
        <Card size="small" className="catalog-objects" title={<Space><TableOutlined />{selectedSchema?.name ?? '对象清单'}</Space>}
          extra={<Button size="small" onClick={() => update({ expand: expanded ? '0' : null })}>{expanded ? '收起' : '展开'}</Button>}>
          <Input allowClear prefix="搜索对象" placeholder="表或视图名称" value={filter} onChange={(event) => setFilter(event.target.value)} style={{ marginBottom: 12 }} />
          <Table<CatalogObjectSummary> rowKey={(item) => `${item.type}:${item.name}`} size="small" dataSource={visible} loading={loading} pagination={{ pageSize: 10, showSizeChanger: false }} scroll={{ x: 300 }}
            rowClassName={(item) => item.name === objectName && item.type === objectType ? 'catalog-selected-row' : ''}
            columns={[
              { title: '名称', dataIndex: 'name', render: (name: string) => <Typography.Text code>{name}</Typography.Text> },
              { title: '类型', dataIndex: 'type', width: 80, render: (type: string) => <Tag color={type === 'table' ? 'blue' : 'purple'}>{type === 'table' ? '表' : '视图'}</Tag> },
            ]} onRow={(item) => ({ onClick: () => selectObject(item), style: { cursor: 'pointer' } })} />
        </Card>
        <Card title="对象结构" size="small" className="catalog-detail" loading={objectLoading}>
          {object ? <>
            <Space wrap><Typography.Title level={4}>{object.name}</Typography.Title><Tag>{object.type === 'table' ? '表' : '视图'}</Tag></Space>
            {object.comment && <Typography.Paragraph type="secondary">{object.comment}</Typography.Paragraph>}
            <Typography.Text strong>列（{object.columns.length}）</Typography.Text>
            <Table size="small" rowKey="name" dataSource={object.columns} pagination={false} scroll={{ x: 520 }} columns={[
              { title: '列名', dataIndex: 'name', width: 130 },
              { title: '类型', dataIndex: 'type', width: 120, ellipsis: true },
              { title: '约束', key: 'constraints', width: 120, render: (_, column) => <Space size={2}>{column.primary_key && <Tag color="gold">主键</Tag>}{column.nullable ? <Tag>可空</Tag> : <Tag color="default">非空</Tag>}</Space> },
              { title: '默认值', dataIndex: 'default', width: 110, render: (value?: string) => value ?? '—' },
              { title: '说明', dataIndex: 'comment', ellipsis: true, render: (value: string) => value || '—' },
            ]} />
            <Typography.Title level={5} className="catalog-index-title">索引（{object.indexes.length}）</Typography.Title>
            {object.indexes.length ? <List size="small" dataSource={object.indexes} renderItem={(index) => <List.Item><Space wrap><Typography.Text code>{index.name}</Typography.Text>{index.unique && <Tag color="green">唯一</Tag>}<Typography.Text type="secondary">{index.columns.join(', ')}</Typography.Text></Space></List.Item>} /> : <Typography.Text type="secondary">无索引</Typography.Text>}
          </> : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="选择表或视图查看列与索引" />}
        </Card>
      </div>
      {expanded && selectedSchema && <Card size="small" title={`${selectedSchema.name} 全部对象（${selectedSchema.objects.length}）`} className="catalog-expanded">
        <Space wrap>{selectedSchema.objects.map((item) => <Button key={`${item.type}:${item.name}`} size="small" onClick={() => selectObject(item)}>{item.name}</Button>)}</Space>
      </Card>}
    </div>
    <DataSourceFormModal open={formOpen} source={editing} drivers={drivers} onCancel={() => setFormOpen(false)} onSaved={(saved) => {
      setFormOpen(false); setRevision((value) => value + 1);
      setSources((current) => [saved, ...current.filter((item) => item.id !== saved.id)]);
      update({ ds: String(saved.id), node: null, object: null, type: null });
    }} />
    </main>
  );
}
