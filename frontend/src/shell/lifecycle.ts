import type { PageLifecycle } from './types';

export function pageLifecycle(title: string): PageLifecycle {
  return {
    onActivate: ({ setTitle }) => setTitle(`${title} · go-tab`),
    onDeactivate: ({ setTitle }) => setTitle('go-tab'),
  };
}
