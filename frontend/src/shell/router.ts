import type { ShellPageDefinition } from './types';

export const HOME_PATH = '/';

export function normalizePath(path: string): string {
  const pathname = path.split(/[?#]/, 1)[0] || HOME_PATH;
  if (pathname === HOME_PATH) return HOME_PATH;
  return pathname.replace(/\/+$/, '');
}

export function initialPagePath(path: string, pages: ShellPageDefinition[]): string {
  const normalized = normalizePath(path);
  if (pages.some((page) => page.path === normalized)) return normalized;
  return pages[0]?.path ?? HOME_PATH;
}

export function replacePath(path: string): void {
  window.history.replaceState({ goTabPage: path }, '', path);
}

export function pushPath(path: string): void {
  window.history.pushState({ goTabPage: path }, '', path);
}
