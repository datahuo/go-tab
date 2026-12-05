import { lazy } from 'react';
import { TableOutlined } from '@ant-design/icons';
import { pageLifecycle } from '../../shell/lifecycle';
import type { ShellPageDefinition } from '../../shell/types';

const definition: ShellPageDefinition = {
  id: 'mounts',
  path: '/mounts',
  title: '数据挂载',
  subtitle: '按表格引擎隔离配置与只读预览',
  Icon: TableOutlined,
  requiredPermission: 'mount.read',
  group: '数据管理',
  order: 20,
  component: lazy(() => import('./MountsPage').then((module) => ({ default: module.MountsPage }))),
  lifecycle: pageLifecycle('数据挂载'),
};

export default definition;
