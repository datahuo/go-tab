import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { LogoutOutlined, TableOutlined } from '@ant-design/icons';
import { Button, ConfigProvider, Empty, Layout, Menu, Select, Space, Tag, Typography } from 'antd';
import { Navigate, Route, Routes, useLocation, useNavigate } from 'react-router-dom';
import type { AuthIdentity } from './api/types';
import { api } from './api/client';
import { PageHost } from './shell/PageHost';
import { accessiblePages, pageRegistry } from './shell/registry';
import { normalizePath } from './shell/router';
import { themeRegistry } from './shell/themes';
import { SHELL_GROUPS, type PageLeaveGuard, type ShellPageDefinition, type ShellThemeID } from './shell/types';

const { Header, Sider, Content } = Layout;
const { Title, Text } = Typography;
const THEME_KEY = 'go-tab.shell-theme';

function storedTheme(): ShellThemeID {
  const value = localStorage.getItem(THEME_KEY) ?? '';
  return themeRegistry.byID[value] ? value : themeRegistry.defaultTheme.id;
}

export default function App({ identity, onLogout }: { identity: AuthIdentity; onLogout: () => void }) {
  const can = useCallback((code: string) => identity.capabilities.includes(code), [identity]);
  const pages = useMemo(() => accessiblePages(identity.capabilities), [identity]);
  const location = useLocation();
  const routerNavigate = useNavigate();
  const [themeID, setThemeID] = useState<ShellThemeID>(storedTheme);
  const [headerActions, setHeaderActions] = useState<ReactNode>(null);
  const leaveGuard = useRef<PageLeaveGuard | undefined>(undefined);
  const path = normalizePath(location.pathname);
  const currentPage = pages.find((page) => page.path === path);
  const theme = themeRegistry.byID[themeID] ?? themeRegistry.defaultTheme;

  const registerLeaveGuard = useCallback((guard?: PageLeaveGuard) => { leaveGuard.current = guard; }, []);
  const navigate = useCallback(async (nextPath: string) => {
    const target = normalizePath(nextPath);
    if (!pages.some((page) => page.path === target) || target === path) return;
    if (leaveGuard.current && !(await leaveGuard.current())) return;
    routerNavigate(target);
  }, [pages, path, routerNavigate]);

  useEffect(() => { setHeaderActions(null); }, [currentPage?.id]);
  useEffect(() => {
    if (!can('workspace.read') || !currentPage || currentPage.group === '工作台') return;
    void api.recordWorkspaceVisit({ path: currentPage.path, title: currentPage.title }).catch(() => undefined);
  }, [can, currentPage]);
  useEffect(() => {
    localStorage.setItem(THEME_KEY, theme.id);
    document.documentElement.style.colorScheme = 'light';
  }, [theme]);

  const setTitle = useCallback((title: string) => { document.title = title; }, []);
  const themeStyle = { ...theme.variables, '--shell-primary': theme.tokens.colorPrimary } as CSSProperties;
  const menuItems = SHELL_GROUPS.map((group) => {
    const children = pages.filter((page) => !page.hidden && (page.group ?? '工作台') === group && !page.parent);
    if (children.length === 0) return null;
    return {
      key: group,
      type: 'group' as const,
      label: group,
      children: children.map((page) => ({
        key: page.path,
        icon: <page.Icon />,
        label: <span><span className="shell-menu-title">{page.title}</span><span className="shell-menu-subtitle">{page.subtitle}</span></span>,
      })),
    };
  }).filter((item) => item !== null);
  const breadcrumbs = useMemo(() => {
    if (!currentPage) return [];
    const chain: ShellPageDefinition[] = [currentPage];
    let parent = currentPage.parent ? pageRegistry.byID[currentPage.parent] : undefined;
    while (parent && chain.length < 8) {
      chain.unshift(parent);
      parent = parent.parent ? pageRegistry.byID[parent.parent] : undefined;
    }
    return chain;
  }, [currentPage]);

  return (
    <ConfigProvider theme={{ token: theme.tokens }}>
      <Layout className="shell" style={themeStyle}>
        <Sider width={224} className="shell-sidebar" theme="light">
          <div className="shell-brand"><span className="brand-mark"><TableOutlined /></span><div><Title level={4} className="brand-title">go-tab</Title><Text type="secondary">数据工作台</Text></div></div>
          <Menu className="shell-menu" mode="inline" selectedKeys={currentPage ? [currentPage.path] : []} items={menuItems} onClick={({ key }) => void navigate(key)} />
          <div className="shell-account">
            <Text className="shell-account-name">{identity.display_name}</Text>
            <Text type="secondary" className="shell-account-username">@{identity.username}</Text>
            <Space wrap size={8}><Tag>{identity.roles.join('、') || '无角色'}</Tag><Button icon={<LogoutOutlined />} onClick={onLogout}>退出</Button></Space>
          </div>
        </Sider>
        <Layout className="shell-main">
          <Header className="shell-header">
            <div className="shell-heading">
              <Text className="breadcrumb">{breadcrumbs.map((page) => page.title).join(' / ') || '工作台'}</Text>
              <Title level={4} className="page-title">{currentPage?.title ?? (pages.length ? '页面不存在或无权访问' : '当前账号没有可访问页面')}</Title>
            </div>
            <Space wrap align="center" className="shell-header-actions">
              {headerActions}
              <Text type="secondary">主题</Text><Select aria-label="工作台主题" size="small" value={theme.id} onChange={setThemeID} options={themeRegistry.themes.map((item) => ({ value: item.id, label: item.name }))} />
            </Space>
          </Header>
          <Content className={`shell-content${currentPage?.fullWidth ? ' shell-content-wide' : ''}`}>
            <Routes>
              <Route path="/" element={pages.length ? <Navigate to={pages[0].path} replace /> : <div className="page-empty"><Empty description="当前账号没有可访问的工作台页面" /><Button onClick={onLogout}>退出登录</Button></div>} />
              {pages.map((page) => <Route key={page.id} path={page.path} element={<PageHost key={page.id} page={page} identity={identity} can={can} navigate={(next) => void navigate(next)} registerLeaveGuard={registerLeaveGuard} setTitle={setTitle} setHeaderActions={setHeaderActions} />} />)}
              <Route path="*" element={pages.length ? <Navigate to={pages[0].path} replace /> : <div className="page-empty"><Empty description="当前账号没有可访问的工作台页面" /><Button onClick={onLogout}>退出登录</Button></div>} />
            </Routes>
          </Content>
        </Layout>
      </Layout>
    </ConfigProvider>
  );
}
