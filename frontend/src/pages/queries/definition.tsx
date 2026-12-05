import { lazy } from 'react';
import { FileTextOutlined } from '@ant-design/icons';
import { pageLifecycle } from '../../shell/lifecycle';
import type { ShellPageDefinition } from '../../shell/types';

const QueriesPage = lazy(() => import('../QueriesPage').then((module) => ({ default: module.QueriesPage })));

const definition: ShellPageDefinition = {
  id: 'queries',
  path: '/queries',
  title: '持久化查询',
  subtitle: '绑定数据源、声明参数并只读执行',
  Icon: FileTextOutlined,
  requiredPermission: 'query.read',
  group: '数据管理',
  order: 30,
  component: (props) => <QueriesPage canWrite={props.can('query.write')} canExecute={props.can('query.execute')} />,
  lifecycle: pageLifecycle('持久化查询'),
};

export default definition;
