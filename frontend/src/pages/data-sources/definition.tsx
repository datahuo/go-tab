import { lazy } from 'react';
import { CloudServerOutlined } from '@ant-design/icons';
import { pageLifecycle } from '../../shell/lifecycle';
import type { ShellPageDefinition } from '../../shell/types';

const DataSourcesPage = lazy(() => import('../DataSourcesPage').then((module) => ({ default: module.DataSourcesPage })));

const definition: ShellPageDefinition = {
  id: 'data-sources',
  path: '/data-sources',
  title: '数据源管理',
  subtitle: '服务端连接配置、驱动目录与凭据脱敏',
  Icon: CloudServerOutlined,
  requiredPermission: 'datasource.read',
  order: 20,
  component: (props) => <DataSourcesPage canWrite={props.can('datasource.write')} />,
  lifecycle: pageLifecycle('数据源管理'),
};

export default definition;
