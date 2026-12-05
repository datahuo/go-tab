import { lazy } from 'react';
import { ConsoleSqlOutlined } from '@ant-design/icons';
import { pageLifecycle } from '../../shell/lifecycle';
import type { ShellPageDefinition } from '../../shell/types';

const QueryWorkbench = lazy(() => import('./QueryWorkbench').then((module) => ({ default: module.QueryWorkbench })));

const definition: ShellPageDefinition = {
  id: 'query-workbench',
  path: '/query',
  title: '查询工作台',
  subtitle: '多标签临时 SQL、参数绑定、结果预览、收藏与历史',
  Icon: ConsoleSqlOutlined,
  requiredPermission: 'query.execute',
  group: '数据管理',
  order: 25,
  component: () => <QueryWorkbench />,
  lifecycle: pageLifecycle('查询工作台'),
};

export default definition;
