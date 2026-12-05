import { lazy } from 'react';
import { ToolOutlined } from '@ant-design/icons';
import { pageLifecycle } from '../../shell/lifecycle';
import type { ShellPageDefinition } from '../../shell/types';

const DevtoolsPage = lazy(() => import('./DevtoolsPage').then((module) => ({ default: module.DevtoolsPage })));

const definition: ShellPageDefinition = {
  id: 'devtools',
  path: '/devtools',
  title: '开发者工具',
  subtitle: '运行时环境与元数据库 Schema 只读诊断',
  Icon: ToolOutlined,
  requiredPermission: 'ops.manage',
  group: '平台管理',
  order: 50,
  component: ({ identity }) => <DevtoolsPage identity={identity} />,
  lifecycle: pageLifecycle('开发者工具'),
};

export default definition;
