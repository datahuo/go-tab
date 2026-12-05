import { lazy } from 'react';
import { SafetyCertificateOutlined } from '@ant-design/icons';
import { pageLifecycle } from '../../shell/lifecycle';
import type { ShellPageDefinition } from '../../shell/types';

const AdminPage = lazy(() => import('../AdminPage').then((module) => ({ default: module.AdminPage })));

const definition: ShellPageDefinition = {
  id: 'admin',
  path: '/admin',
  title: '用户与权限',
  subtitle: '用户、角色、权限码与资源级授权',
  Icon: SafetyCertificateOutlined,
  requiredPermission: 'auth.manage',
  group: '平台管理',
  order: 40,
  component: ({ identity }) => <AdminPage identity={identity} />,
  lifecycle: pageLifecycle('用户与权限'),
};

export default definition;
