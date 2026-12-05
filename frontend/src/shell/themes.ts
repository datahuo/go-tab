import type { ShellThemeDefinition, ThemeRegistry } from './types';

const discovered = import.meta.glob<ShellThemeDefinition>('./themes/*/definition.ts', {
  eager: true,
  import: 'default',
});

export function createThemeRegistry(definitions: ShellThemeDefinition[]): ThemeRegistry {
  const themes: ShellThemeDefinition[] = [];
  const byID: Record<string, ShellThemeDefinition> = {};
  for (const theme of definitions) {
    if (!theme || !/^[a-z][a-z0-9-]{0,31}$/.test(theme.id)) {
      throw new Error('Shell 主题 definition 缺少有效 ID');
    }
    if (byID[theme.id]) {
      throw new Error(`Shell 主题 ID 重复：${theme.id}`);
    }
    if (!theme.name.trim() || !theme.description.trim() || !Number.isInteger(theme.order)) {
      throw new Error(`Shell 主题 ${theme.id} 缺少名称、说明或有效排序`);
    }
    if (!/^#[0-9a-fA-F]{6}$/.test(theme.tokens?.colorPrimary) || !/^#[0-9a-fA-F]{6}$/.test(theme.tokens?.colorInfo)) {
      throw new Error(`Shell 主题 ${theme.id} 缺少有效颜色`);
    }
    if (!Number.isInteger(theme.tokens.borderRadius) || theme.tokens.borderRadius < 0 || theme.tokens.borderRadius > 24) {
      throw new Error(`Shell 主题 ${theme.id} 的圆角无效`);
    }
    for (const [name, value] of Object.entries(theme.variables ?? {})) {
      if (!name.startsWith('--shell-') || typeof value !== 'string' || !value.trim()) {
        throw new Error(`Shell 主题 ${theme.id} 的 CSS 变量无效：${name}`);
      }
    }
    byID[theme.id] = theme;
    themes.push(theme);
  }
  if (themes.length === 0) {
    throw new Error('Shell 至少需要注册一个主题');
  }
  themes.sort((left, right) => left.order - right.order || left.id.localeCompare(right.id));
  return { themes, byID, defaultTheme: themes[0] };
}

export const themeRegistry = createThemeRegistry(Object.values(discovered));
