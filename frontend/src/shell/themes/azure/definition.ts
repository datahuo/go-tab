import type { ShellThemeDefinition } from '../../types';

const definition: ShellThemeDefinition = {
  id: 'azure',
  name: '晴空蓝',
  description: '清晰、克制的默认工作台主题',
  order: 10,
  tokens: {
    colorPrimary: '#2563eb',
    colorInfo: '#2563eb',
    borderRadius: 10,
    fontFamily: 'Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif',
  },
  variables: {
    '--shell-accent': '#2563eb',
    '--shell-accent-soft': '#eaf1ff',
    '--shell-page': '#f4f7fb',
    '--shell-gradient': 'rgba(37, 99, 235, 0.06)',
  },
};

export default definition;
