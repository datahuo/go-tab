import { useEffect, useMemo, useState } from 'react';
import { ArrowRightOutlined, ClockCircleOutlined, DeleteOutlined, FolderOpenOutlined, SearchOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Empty, Input, List, Space, Tag, Typography, message } from 'antd';
import { api } from '../../api/client';
import type { WorkspaceVisit } from '../../api/types';
import { accessiblePages } from '../../shell/registry';
import type { ShellPageDefinition, ShellPageProps } from '../../shell/types';

const { Title, Text, Paragraph } = Typography;

function formatTime(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  const today = new Date();
  const sameDay = date.toDateString() === today.toDateString();
  return `${sameDay ? '今天' : date.toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric' })} ${date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })}`;
}

function matches(page: ShellPageDefinition, keyword: string): boolean {
  const value = keyword.trim().toLowerCase();
  return !value || `${page.title} ${page.subtitle} ${page.group ?? ''}`.toLowerCase().includes(value);
}

export function WorkspacePage({ identity, navigate, setHeaderActions }: ShellPageProps) {
  const [keyword, setKeyword] = useState('');
  const [visits, setVisits] = useState<WorkspaceVisit[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);
  const pages = useMemo(() => accessiblePages(identity.capabilities), [identity.capabilities]);
  const available = useMemo(() => pages.filter((page) => page.id !== 'workspace'), [pages]);
  const filtered = useMemo(() => available.filter((page) => matches(page, keyword)), [available, keyword]);
  const recent = useMemo(() => visits.flatMap((visit) => {
    const page = pages.find((candidate) => candidate.path === visit.path);
    return page && page.id !== 'workspace' ? [{ ...visit, page }] : [];
  }), [pages, visits]);

  const load = async () => {
    setLoading(true);
    setLoadError(false);
    try { setVisits((await api.workspaceVisits()).items); }
    catch { setLoadError(true); }
    finally { setLoading(false); }
  };

  useEffect(() => { void load(); }, [identity.user_id]);
  useEffect(() => {
    setHeaderActions?.(<Button icon={<ClockCircleOutlined />} onClick={() => void load()}>刷新最近访问</Button>);
    return () => setHeaderActions?.(null);
  }, [setHeaderActions]);

  const clear = async () => {
    try {
      await api.clearWorkspaceVisits();
      setVisits([]);
      message.success('最近访问已清空');
    } catch (error) { message.error(error instanceof Error ? error.message : '清空失败'); }
  };

  const today = new Date().toLocaleDateString('zh-CN', { year: 'numeric', month: 'long', day: 'numeric', weekday: 'long' });
  const hour = new Date().getHours();
  const greeting = hour < 6 ? '夜深了' : hour < 12 ? '早上好' : hour < 18 ? '下午好' : '晚上好';

  return (
    <main className="workspace-page">
      <section className="workspace-hero">
        <div>
          <Text className="workspace-date">{today}</Text>
          <Title level={2}>{greeting}，{identity.display_name}</Title>
          <Paragraph>从这里搜索功能、继续最近工作，或打开个人空间整理你的文件。</Paragraph>
        </div>
        <Button size="large" icon={<FolderOpenOutlined />} onClick={() => message.info('个人空间将在后续阶段开放')}>个人空间</Button>
      </section>

      <Card className="workspace-search-card" styles={{ body: { padding: 0 } }}>
        <Input className="workspace-search" aria-label="搜索功能" allowClear size="large" prefix={<SearchOutlined />} placeholder="搜索功能，例如：查询、数据源、看板" value={keyword} onChange={(event) => setKeyword(event.target.value)} />
      </Card>

      <section className="workspace-section" aria-labelledby="common-functions">
        <div className="workspace-section-heading"><Title id="common-functions" level={4}>常用功能</Title><Text type="secondary">来自你有权访问的菜单</Text></div>
        <div className="workspace-function-grid">
          {available.slice(0, 4).map((page) => <button key={page.id} type="button" className="workspace-function-card" onClick={() => void navigate(page.path)}>
            <span className="workspace-function-icon"><page.Icon /></span>
            <span className="workspace-function-title">{page.title}</span>
            <span className="workspace-function-subtitle">{page.subtitle}</span>
            <ArrowRightOutlined className="workspace-function-arrow" />
          </button>)}
        </div>
      </section>

      <section className="workspace-section" aria-labelledby="recent-functions">
        <div className="workspace-section-heading">
          <Title id="recent-functions" level={4}>最近访问</Title>
          <Space><Tag>{recent.length}</Tag><Button type="text" danger icon={<DeleteOutlined />} disabled={recent.length === 0} onClick={() => void clear()}>清空</Button></Space>
        </div>
        {loadError ? <Alert type="warning" showIcon title="最近访问暂时无法加载" action={<Button onClick={() => void load()}>重试</Button>} /> : (
          <Card loading={loading} styles={{ body: { padding: recent.length ? '4px 20px' : '28px' } }}>
            {recent.length ? <List dataSource={recent} split={false} renderItem={(item) => <List.Item key={item.id} actions={[<Button key="open" type="link" icon={<ArrowRightOutlined />} onClick={() => void navigate(item.path)}>继续</Button>]}>
              <List.Item.Meta avatar={<item.page.Icon />} title={<Button type="link" className="workspace-recent-title" onClick={() => void navigate(item.path)}>{item.page.title}</Button>} description={item.page.subtitle} />
              <Text type="secondary">{formatTime(item.last_visited_at)}</Text>
            </List.Item>} /> : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无最近访问，打开一个功能后会自动记录" />}
          </Card>
        )}
      </section>

      <section className="workspace-section" aria-labelledby="all-functions">
        <div className="workspace-section-heading"><Title id="all-functions" level={4}>{keyword.trim() ? '搜索结果' : '全部功能'}</Title><Text type="secondary">{filtered.length} 项</Text></div>
        {filtered.length ? <div className="workspace-function-grid workspace-function-grid-all">
          {filtered.map((page) => <button key={page.id} type="button" className="workspace-function-card" onClick={() => void navigate(page.path)}>
            <span className="workspace-function-icon"><page.Icon /></span>
            <span className="workspace-function-title">{page.title}</span>
            <span className="workspace-function-subtitle">{page.subtitle}</span>
            <ArrowRightOutlined className="workspace-function-arrow" />
          </button>)}
        </div> : <Card><Empty description={keyword.trim() ? `没有找到“${keyword.trim()}”相关功能` : '当前账号暂无可用功能'} /></Card>}
      </section>
    </main>
  );
}
