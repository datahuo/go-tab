import { TableOutlined } from '@ant-design/icons';
import type { EngineDefinition, EngineRendererProps } from '../types';
import { AntdConfigPanel } from './AntdConfigPanel';
import { AntdRenderer } from './AntdRenderer';
import type { AntdTableConfig } from './config';

const definition: EngineDefinition = {
  id: 'antd-table',
  defaultConfig: () => ({ columns: [], page_size: 20, bordered: true, striped: false, size: 'middle' }),
  ConfigPanel: AntdConfigPanel,
  Renderer: (props: EngineRendererProps) => <AntdRenderer {...props} config={props.config as AntdTableConfig} />,
  Icon: TableOutlined,
  color: 'blue',
};

export default definition;
