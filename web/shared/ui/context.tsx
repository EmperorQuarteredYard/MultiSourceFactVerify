import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import type { Api } from '../api/endpoints';
import type { Mode } from '../api/client';
import type { SessionState, SessionStore } from '../api/session';
import { errorMessage } from '../api/errors';

export interface AppRuntime {
  api: Api;
  mode: Mode;
  baseUrl: string;
  session: SessionStore;
}

export const AppContext = createContext<AppRuntime | null>(null);

export function useApp(): AppRuntime {
  const runtime = useContext(AppContext);
  if (!runtime) throw new Error('AppContext 未装配');
  return runtime;
}

/** 订阅会话变化（登录、刷新、额度变化后重渲染）。 */
export function useSession(): SessionState {
  const { session } = useApp();
  const [, bump] = useState(0);
  useEffect(() => session.subscribe(() => bump((n) => n + 1)), [session]);
  return session.get();
}

export interface QueryResult<T> {
  data: T | null;
  error: string | null;
  loading: boolean;
  reload: () => void;
}

/** 轻量请求 hook：deps 变化或 reload() 时重跑，卸载后丢弃结果。 */
export function useApiQuery<T>(loader: () => Promise<T>, deps: unknown[]): QueryResult<T> {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [tick, setTick] = useState(0);
  const loaderRef = useRef(loader);
  loaderRef.current = loader;

  useEffect(() => {
    let alive = true;
    setLoading(true);
    setError(null);
    loaderRef.current().then(
      (value) => {
        if (!alive) return;
        setData(value);
        setLoading(false);
      },
      (err: unknown) => {
        if (!alive) return;
        setError(errorMessage(err));
        setLoading(false);
      },
    );
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tick, ...deps]);

  const reload = useCallback(() => setTick((n) => n + 1), []);
  return { data, error, loading, reload };
}

/** 变更操作：immutable 的 pending / error / run。 */
export function useAction(): {
  pending: boolean;
  error: string | null;
  run: (fn: () => Promise<unknown>) => Promise<boolean>;
  clearError: () => void;
} {
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const run = useCallback(async (fn: () => Promise<unknown>) => {
    setPending(true);
    setError(null);
    try {
      await fn();
      return true;
    } catch (err) {
      setError(errorMessage(err));
      return false;
    } finally {
      setPending(false);
    }
  }, []);
  return { pending, error, run, clearError: () => setError(null) };
}
