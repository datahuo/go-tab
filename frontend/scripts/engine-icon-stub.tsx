import { forwardRef } from 'react';

// 自动发现冒烟测试只替代图标组件，避免 Node SSR 的 CommonJS 互操作差异；
// 使用 forwardRef 与真实 Ant Design 图标保持一致，渲染器仍由浏览器验收覆盖。
export const TableOutlined = forwardRef(() => null);
export const AppstoreOutlined = forwardRef(() => null);
export const SafetyCertificateOutlined = forwardRef(() => null);
export const CloudServerOutlined = forwardRef(() => null);
export const FileTextOutlined = forwardRef(() => null);
export const CaretRightOutlined = forwardRef(() => null);
export const DeleteOutlined = forwardRef(() => null);
export const PlusOutlined = forwardRef(() => null);
export const ReloadOutlined = forwardRef(() => null);
export const SaveOutlined = forwardRef(() => null);
export const CheckCircleTwoTone = forwardRef(() => null);
export const DatabaseOutlined = forwardRef(() => null);
export const ApartmentOutlined = forwardRef(() => null);
export const DashboardOutlined = forwardRef(() => null);
export const ConsoleSqlOutlined = forwardRef(() => null);
export const ToolOutlined = forwardRef(() => null);
export const ApiOutlined = forwardRef(() => null);
