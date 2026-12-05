import { Suspense, useEffect, useRef } from 'react';
import { Spin } from 'antd';
import type { ReactNode } from 'react';
import type { PageLifecycleContext, ShellPageDefinition, ShellPageProps } from './types';

interface Props {
  page: ShellPageDefinition;
  identity: ShellPageProps['identity'];
  can: ShellPageProps['can'];
  navigate: ShellPageProps['navigate'];
  registerLeaveGuard: ShellPageProps['registerLeaveGuard'];
  setTitle: (title: string) => void;
  setHeaderActions: (actions: ReactNode) => void;
}

export function PageHost({ page, identity, can, navigate, registerLeaveGuard, setTitle, setHeaderActions }: Props) {
  const context = useRef<PageLifecycleContext>({ path: page.path, title: page.title, identity, can, navigate, setTitle });
  context.current = { path: page.path, title: page.title, identity, can, navigate, setTitle };
  const Page = page.component;

  useEffect(() => {
    const activeContext = context.current;
    const cleanup = page.lifecycle?.onActivate?.(activeContext);
    return () => {
      if (typeof cleanup === 'function') cleanup();
      page.lifecycle?.onDeactivate?.(activeContext);
    };
  }, [page]);

  return <Suspense fallback={<div className="page-loading"><Spin size="large" /></div>}><Page identity={identity} can={can} navigate={navigate} registerLeaveGuard={registerLeaveGuard} setHeaderActions={setHeaderActions} /></Suspense>;
}
