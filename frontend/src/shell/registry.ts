import type { PageRegistry, ShellPageDefinition } from './types';

const discovered = import.meta.glob<ShellPageDefinition>('../pages/*/definition.tsx', {
  eager: true,
  import: 'default',
});

function isComponent(value: unknown): boolean {
  return typeof value === 'function' || (typeof value === 'object' && value !== null && '$$typeof' in value);
}

export function createPageRegistry(definitions: ShellPageDefinition[]): PageRegistry {
  const pages: ShellPageDefinition[] = [];
  const byID: Record<string, ShellPageDefinition> = {};
  const byPath: Record<string, ShellPageDefinition> = {};
  for (const definition of definitions) {
    if (!definition || !/^[a-z][a-z0-9-]{0,31}$/.test(definition.id)) {
      throw new Error('Shell 页面 definition 缺少有效 ID');
    }
    if (byID[definition.id]) {
      throw new Error(`Shell 页面 ID 重复：${definition.id}`);
    }
    if (!/^\/[a-z0-9][a-z0-9/-]*$/.test(definition.path) || definition.path.endsWith('/')) {
      throw new Error(`Shell 页面 ${definition.id} 的路径无效：${definition.path}`);
    }
    if (byPath[definition.path]) {
      throw new Error(`Shell 页面路径重复：${definition.path}`);
    }
    if (!definition.title.trim() || !definition.subtitle.trim() || !isComponent(definition.Icon) || !isComponent(definition.component)) {
      throw new Error(`Shell 页面 ${definition.id} 缺少标题、说明或组件`);
    }
    if (!/^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+$/.test(definition.requiredPermission)) {
      throw new Error(`Shell 页面 ${definition.id} 缺少有效权限码`);
    }
    if (definition.group !== undefined && !['工作台', '数据管理', '报表看板', '平台管理'].includes(definition.group)) {
      throw new Error(`Shell 页面 ${definition.id} 的分区无效`);
    }
    if (definition.parent !== undefined && !/^[a-z][a-z0-9-]{0,31}$/.test(definition.parent)) {
      throw new Error(`Shell 页面 ${definition.id} 的父页面无效`);
    }
    if (!Number.isInteger(definition.order)) {
      throw new Error(`Shell 页面 ${definition.id} 的排序无效`);
    }
    if (definition.lifecycle?.onActivate !== undefined && typeof definition.lifecycle.onActivate !== 'function') {
      throw new Error(`Shell 页面 ${definition.id} 的 onActivate 无效`);
    }
    if (definition.lifecycle?.onDeactivate !== undefined && typeof definition.lifecycle.onDeactivate !== 'function') {
      throw new Error(`Shell 页面 ${definition.id} 的 onDeactivate 无效`);
    }
    byID[definition.id] = definition;
    byPath[definition.path] = definition;
    pages.push(definition);
  }
  if (pages.length === 0) {
    throw new Error('Shell 至少需要注册一个页面');
  }
  pages.sort((left, right) => left.order - right.order || left.id.localeCompare(right.id));
  return { pages, byID, byPath };
}

export const pageRegistry = createPageRegistry(Object.values(discovered));

export function accessiblePages(capabilities: string[], registry: PageRegistry = pageRegistry): ShellPageDefinition[] {
  return registry.pages.filter((page) => capabilities.includes(page.requiredPermission));
}
