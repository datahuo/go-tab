import { lazy } from 'react';
import { AppstoreOutlined } from '@ant-design/icons';
import { pageLifecycle } from '../../shell/lifecycle';
import type { ShellPageDefinition } from '../../shell/types';

const WorkspacePage = lazy(() => import('./WorkspacePage').then((module) => ({ default: module.WorkspacePage })));

const definition: ShellPageDefinition = {
  id: 'workspace',
  path: '/workspace',
  title: '个人工作台',
  subtitle: '搜索功能、继续最近工作并进入个人空间',
  Icon: AppstoreOutlined,
  requiredPermission: 'workspace.read',
  group: '工作台',
  order: 0,
  component: WorkspacePage,
  lifecycle: pageLifecycle('个人工作台'),
};

export default definition;
