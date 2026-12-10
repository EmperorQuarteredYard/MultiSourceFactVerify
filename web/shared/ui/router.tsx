// 极简 hash 路由：筛选条件必须落在 URL 上（08 §5.2），刷新与分享都要能还原。
import { useCallback, useEffect, useState } from 'react';

export interface Route {
  path: string;
  query: URLSearchParams;
  href: string;
}

function parseHash(hash: string): Route {
  const raw = hash.replace(/^#/, '') || '/';
  const i = raw.indexOf('?');
  const path = i >= 0 ? raw.slice(0, i) : raw;
  const query = new URLSearchParams(i >= 0 ? raw.slice(i + 1) : '');
  return { path: path || '/', query, href: raw };
}

export function buildHref(path: string, query?: Record<string, string | number | boolean | null | undefined>): string {
  const usp = new URLSearchParams();
  for (const [k, v] of Object.entries(query ?? {})) {
    if (v === undefined || v === null || v === '') continue;
    usp.set(k, String(v));
  }
  const qs = usp.toString();
  return qs ? `${path}?${qs}` : path;
}

export function navigate(path: string, query?: Record<string, string | number | boolean | null | undefined>): void {
  const next = `#${buildHref(path, query)}`;
  if (globalThis.location.hash === next) return;
  globalThis.location.hash = next;
}

export function useRoute(): Route {
  const [route, setRoute] = useState<Route>(() => parseHash(globalThis.location?.hash ?? ''));
  const onChange = useCallback(() => setRoute(parseHash(globalThis.location.hash)), []);
  useEffect(() => {
    globalThis.addEventListener('hashchange', onChange);
    return () => globalThis.removeEventListener('hashchange', onChange);
  }, [onChange]);
  return route;
}

export function useNavigate(): (path: string, query?: Record<string, string | number | boolean | null | undefined>) => void {
  return navigate;
}

/** 只替换 query，保留当前路径。 */
export function useSetQuery(): (patch: Record<string, string | number | null | undefined>) => void {
  const route = useRoute();
  return (patch) => {
    const merged: Record<string, string | number | null | undefined> = {};
    route.query.forEach((v, k) => {
      merged[k] = v;
    });
    for (const [k, v] of Object.entries(patch)) {
      if (v === null || v === undefined || v === '') delete merged[k];
      else merged[k] = v;
    }
    navigate(route.path, merged);
  };
}
