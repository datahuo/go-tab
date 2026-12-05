import { lazy } from 'react';
import { ApiOutlined } from '@ant-design/icons';
import { pageLifecycle } from '../../shell/lifecycle';
import type { ShellPageDefinition } from '../../shell/types';

const ExternalServicesPage = lazy(() =>
  import('./ExternalServicesPage').then((module) => ({ default: module.ExternalServicesPage })),
);

const definition: ShellPageDefinition = {
  id: 'external-services',
  path: '/external-services',
  title: '外部服务',
  subtitle: '通用外部服务接线：发现、健康检查与入口',
  Icon: ApiOutlined,
  requiredPermission: 'ops.manage',
  group: '平台管理',
  order: 60,
  component: ({ identity }) => <ExternalServicesPage identity={identity} />,
  lifecycle: pageLifecycle('外部服务'),
};

export default definition;
