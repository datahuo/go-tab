import type { ComponentType, ReactNode } from 'react';
import type { AuthIdentity } from '../api/types';

export type ShellThemeID = string;
export const SHELL_GROUPS = ['工作台', '数据管理', '报表看板', '平台管理'] as const;
export type ShellGroup = typeof SHELL_GROUPS[number];
export type PageLeaveGuard = () => boolean | Promise<boolean>;

export interface ShellThemeDefinition {
  id: ShellThemeID;
  name: string;
  description: string;
  order: number;
  tokens: {
    colorPrimary: string;
    colorInfo: string;
    borderRadius: number;
    fontFamily?: string;
  };
  variables: Record<`--shell-${string}`, string>;
}

export interface PageLifecycleContext {
  path: string;
  title: string;
  identity: AuthIdentity;
  can: (code: string) => boolean;
  navigate: (path: string) => void;
  setTitle: (title: string) => void;
}

export interface PageLifecycle {
  onActivate?: (context: PageLifecycleContext) => void | (() => void);
  onDeactivate?: (context: PageLifecycleContext) => void;
}

export interface ShellPageProps {
  identity: AuthIdentity;
  can: (code: string) => boolean;
  navigate: (path: string) => void;
  registerLeaveGuard: (guard?: PageLeaveGuard) => void;
  setHeaderActions?: (actions: ReactNode) => void;
}

export interface ShellPageDefinition {
  id: string;
  path: string;
  title: string;
  subtitle: string;
  Icon: ComponentType<{ className?: string }>;
  requiredPermission: string;
  group?: ShellGroup;
  parent?: string;
  hidden?: boolean;
  fullWidth?: boolean;
  order: number;
  component: ComponentType<ShellPageProps>;
  lifecycle?: PageLifecycle;
}

export interface PageRegistry {
  pages: ShellPageDefinition[];
  byID: Record<string, ShellPageDefinition>;
  byPath: Record<string, ShellPageDefinition>;
}

export interface ThemeRegistry {
  themes: ShellThemeDefinition[];
  byID: Record<string, ShellThemeDefinition>;
  defaultTheme: ShellThemeDefinition;
}
