import type { EngineDefinition } from './types';

const discovered = import.meta.glob<EngineDefinition>('./*/definition.tsx', {
  eager: true,
  import: 'default',
});

function isComponent(value: unknown): boolean {
  return typeof value === 'function' || (typeof value === 'object' && value !== null && '$$typeof' in value);
}

function buildRegistry(definitions: EngineDefinition[]): Record<string, EngineDefinition> {
  const registry: Record<string, EngineDefinition> = {};
  for (const definition of definitions) {
    if (!definition || !/^[a-z][a-z0-9-]{0,31}$/.test(definition.id)) {
      throw new Error('表格引擎 definition 缺少有效 ID');
    }
    if (registry[definition.id]) {
      throw new Error(`表格引擎 ID 重复：${definition.id}`);
    }
    if (!isComponent(definition.ConfigPanel) || !isComponent(definition.Renderer) || !isComponent(definition.Icon)) {
      throw new Error(`表格引擎 ${definition.id} 缺少配置面板、渲染器或图标`);
    }
    if (typeof definition.color !== 'string' || !/^[a-z][a-z0-9-]{0,31}$/.test(definition.color)) {
      throw new Error(`表格引擎 ${definition.id} 缺少有效展示颜色`);
    }
    const config = definition.defaultConfig();
    if (!config || !Array.isArray(config.columns)) {
      throw new Error(`表格引擎 ${definition.id} 的默认配置必须包含 columns 数组`);
    }
    registry[definition.id] = definition;
  }
  return registry;
}

export const engineRegistry = buildRegistry(Object.values(discovered));
