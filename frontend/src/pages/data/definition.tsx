import { lazy } from 'react';
import { DatabaseOutlined } from '@ant-design/icons';
import { pageLifecycle } from '../../shell/lifecycle';
import type { ShellPageDefinition } from '../../shell/types';

const DataCatalogPage = lazy(() => import('../DataCatalogPage').then((module) => ({ default: module.DataCatalogPage })));

const definition: ShellPageDefinition = {
  id: 'data-catalog',
  path: '/data',
  title: '数据目录',
  subtitle: '按数据源浏览 Schema、表、视图、列与索引',
  Icon: DatabaseOutlined,
  requiredPermission: 'catalog.read',
  group: '数据管理',
  order: 15,
  component: (props) => <DataCatalogPage canWrite={props.can('datasource.write')} />,
  lifecycle: pageLifecycle('数据目录'),
};

export default definition;
