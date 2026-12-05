import type { ShellThemeDefinition } from '../../types';

const definition: ShellThemeDefinition = {
  id: 'jade',
  name: '青瓷绿',
  description: '沉静青绿色，适合长时间数据工作',
  order: 20,
  tokens: {
    colorPrimary: '#0f766e',
    colorInfo: '#0f766e',
    borderRadius: 10,
    fontFamily: 'Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif',
  },
  variables: {
    '--shell-accent': '#0f766e',
    '--shell-accent-soft': '#e6f4f1',
    '--shell-page': '#f2f7f5',
    '--shell-gradient': 'rgba(15, 118, 110, 0.07)',
  },
};

export default definition;
