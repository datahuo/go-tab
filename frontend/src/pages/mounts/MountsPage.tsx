import { useCallback, useEffect, useMemo, useState } from 'react';
import { DatabaseOutlined, FileTextOutlined, PlusOutlined, ReloadOutlined, TableOutlined } from '@ant-design/icons';
import { Button, Card, Empty, Layout, List, Space, Tag, Typography, message } from 'antd';
import { api } from '../../api/client';
import type { EngineID, EngineInfo, Mount } from '../../api/types';
import { MountForm } from '../../components/MountForm';
import { QueryPreview } from '../../components/QueryPreview';
import { engineRegistry } from '../../engines/registry';
import type { EngineDefinition } from '../../engines/types';
import type { PageLeaveGuard } from '../../shell/types';

const { Sider, Content } = Layout;
const { Text } = Typography;

type EngineCatalogItem = EngineInfo & { definition?: EngineDefinition };

interface Props {
  can: (code: string) => boolean;
  registerLeaveGuard: (guard?: PageLeaveGuard) => void;
}

export function MountsPage({ can, registerLeaveGuard }: Props) {
  const [engines, setEngines] = useState<EngineCatalogItem[]>([]);
  const [mounts, setMounts] = useState<Mount[]>([]);
  const [engineID, setEngineID] = useState<EngineID>('');
  const [selectedMount, setSelectedMount] = useState<Mount>();
  const [loading, setLoading] = useState(true);
  const [dirty, setDirty] = useState(false);
  const [formRevision, setFormRevision] = useState(0);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [engineItems, mountResponse] = await Promise.all([api.engines(), api.mounts()]);
      setEngines(engineItems.map((engine) => ({ ...engine, definition: engineRegistry[engine.id] })));
      setMounts(mountResponse.items);
      setEngineID((current) => engineItems.some((engine) => engine.id === current) ? current : engineItems[0]?.id ?? current);
    } catch (error) {
      message.error(error instanceof Error ? error.message : '加载数据失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void load(); }, [load]);

  useEffect(() => {
    registerLeaveGuard(dirty ? () => window.confirm('放弃未保存的修改并离开数据挂载？') : undefined);
    return () => registerLeaveGuard(undefined);
  }, [dirty, registerLeaveGuard]);

  const currentEngine = engines.find((engine) => engine.id === engineID);
  const currentDefinition = currentEngine?.definition;
  const engineMounts = useMemo(() => mounts.filter((mount) => mount.engine === engineID), [mounts, engineID]);

  const confirmDiscard = (action: () => void) => {
    if (!dirty || window.confirm('放弃未保存的修改并切换？')) action();
  };

  const selectMount = (mount: Mount) => confirmDiscard(() => {
    setSelectedMount(mount);
    setFormRevision((revision) => revision + 1);
  });
  const selectEngine = (next: EngineID) => {
    if (next === engineID) return;
    confirmDiscard(() => {
      setEngineID(next);
      setSelectedMount(undefined);
      setFormRevision((revision) => revision + 1);
    });
  };
  const createMount = () => confirmDiscard(() => {
    setSelectedMount(undefined);
    setFormRevision((revision) => revision + 1);
  });
  const saved = (mount: Mount) => {
    setSelectedMount(mount);
    setMounts((current) => [mount, ...current.filter((item) => item.id !== mount.id)]);
  };
  const deleted = (id: number) => {
    setMounts((current) => current.filter((mount) => mount.id !== id));
    setSelectedMount(undefined);
    setFormRevision((revision) => revision + 1);
  };

  if (loading) return <div className="page-loading"><Button loading>正在加载数据挂载</Button></div>;
  if (!currentEngine) {
    return <div className="page-empty"><Empty description="后端没有返回可用的表格引擎" /><Button onClick={() => void load()}>重新加载</Button></div>;
  }

  return (
    <Layout className="mount-workspace">
      <Sider width={300} className="mount-sidebar" theme="light">
        <section className="engine-section">
          <div className="section-heading"><span>表格引擎</span><Text type="secondary">按引擎隔离</Text></div>
          <div className="engine-grid">
            {engines.map((engine) => {
              const Icon = engine.definition?.Icon ?? TableOutlined;
              const count = mounts.filter((mount) => mount.engine === engine.id).length;
              return <button type="button" key={engine.id} className={`engine-card ${engine.id === engineID ? 'active' : ''}`} onClick={() => selectEngine(engine.id)}>
                <span className="engine-card-top"><Icon /><span>{engine.name}</span></span>
                <span className="engine-card-description">{engine.description}</span>
                <span className="engine-card-count">{count} 个挂载</span>
              </button>;
            })}
          </div>
        </section>
        <section className="mount-section">
          <div className="section-heading"><span>{currentEngine.name} 挂载</span><Button type="text" size="small" icon={<ReloadOutlined />} onClick={() => void load()}>刷新</Button></div>
          {can('mount.write') && <Button type="primary" block icon={<PlusOutlined />} className="new-mount-button" onClick={createMount}>新建{currentEngine.name}挂载</Button>}
          <List className="mount-list" dataSource={engineMounts} locale={{ emptyText: <div className="sidebar-empty"><DatabaseOutlined /><span>当前引擎还没有挂载</span></div> }}
            renderItem={(mount) => <List.Item className={`mount-list-item ${selectedMount?.id === mount.id ? 'active' : ''}`} onClick={() => selectMount(mount)}>
              <div className="mount-item-icon"><FileTextOutlined /></div>
              <div className="mount-item-content"><strong>{mount.name}</strong><span>{mount.description || '暂无说明'}</span></div>
              <Tag color={engineRegistry[mount.engine]?.color ?? 'default'}>{mount.engine}</Tag>
            </List.Item>}
          />
        </section>
        <div className="sidebar-footer"><DatabaseOutlined /> SQLite · 显式迁移 · 只读预览</div>
      </Sider>
      <Content className="mount-content">
        <div className="content-grid">
          <div className="configuration-pane">
            <Card className="context-card" size="small"><Space align="center" size={12}>
              <span className="context-icon">{currentDefinition ? <currentDefinition.Icon /> : <TableOutlined />}</span>
              <div><strong>{currentEngine.name} 配置区</strong><Text type="secondary">{currentEngine.description}</Text></div>
            </Space></Card>
            {currentDefinition ? <MountForm key={`${engineID}-${selectedMount?.id ?? 'new'}-${formRevision}`} mount={selectedMount} engine={currentEngine} definition={currentDefinition} onSaved={saved} onDeleted={deleted} onDirtyChange={setDirty} canWrite={can('mount.write')} />
              : <Card className="form-card"><Empty description={`引擎 ${currentEngine.name} 尚未配置前端适配器`} /></Card>}
          </div>
          <div className="preview-pane">
            {currentDefinition ? <QueryPreview key={`${engineID}-${selectedMount?.id ?? 'new'}`} mount={selectedMount} engine={currentEngine} definition={currentDefinition} disabled={dirty} canExecute={can('mount.execute')} />
              : <Card className="preview-card"><Empty description="添加引擎前端 definition 后即可预览" /></Card>}
          </div>
        </div>
      </Content>
    </Layout>
  );
}
