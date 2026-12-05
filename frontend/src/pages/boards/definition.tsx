import { lazy } from 'react';
import { DashboardOutlined } from '@ant-design/icons';
import { pageLifecycle } from '../../shell/lifecycle';
import type { ShellPageDefinition } from '../../shell/types';

const BoardsPage = lazy(() => import('./BoardsPage').then((module) => ({ default: module.BoardsPage })));

const definition: ShellPageDefinition = {
  id: 'boards',
  path: '/boards',
  title: '看板',
  subtitle: '由 manifest 与内容包驱动的只读视图',
  Icon: DashboardOutlined,
  requiredPermission: 'board.read',
  group: '报表看板',
  order: 35,
  component: BoardsPage,
  lifecycle: pageLifecycle('看板'),
};

export default definition;
