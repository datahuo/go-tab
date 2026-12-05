import { Suspense, lazy } from 'react';
import { AppstoreOutlined } from '@ant-design/icons';
import { Spin } from 'antd';
import type { EngineDefinition, EngineRendererProps } from '../types';
import { VTableConfigPanel } from './VTableConfigPanel';
import type { VTableConfig } from './config';

const LazyVTableRenderer = lazy(() => import('./VTableRenderer').then((module) => ({ default: module.VTableRenderer })));

function VTableRendererProxy(props: EngineRendererProps) {
  return (
    <Suspense fallback={<div className="renderer-loading"><Spin tip="正在加载 VTable" /></div>}>
      <LazyVTableRenderer {...props} config={props.config as VTableConfig} />
    </Suspense>
  );
}

const definition: EngineDefinition = {
  id: 'vtable',
  defaultConfig: () => ({ columns: [], frozen_columns: 0, row_height: 36, theme: 'light' }),
  ConfigPanel: VTableConfigPanel,
  Renderer: VTableRendererProxy,
  Icon: AppstoreOutlined,
  color: 'purple',
};

export default definition;
