/** Hash router: the static build has no server to rewrite paths (05 §1). */
import { useEffect, useState } from 'react';

export interface Route {
  path: string;
  params: Record<string, string>;
  query: URLSearchParams;
}

function parse(): Route {
  const hash = typeof location === 'undefined' ? '' : location.hash || '#/dashboard';
  const [path, search] = hash.replace(/^#/, '').split('?');
  return { path: path || '/dashboard', params: {}, query: new URLSearchParams(search || '') };
}

export function navigate(to: string): void {
  if (typeof location !== 'undefined') location.hash = to;
}

/** `useRoute()` re-renders on every hash change. */
export function useRoute(): Route {
  const [route, setRoute] = useState<Route>(parse);
  useEffect(() => {
    const onChange = () => setRoute(parse());
    window.addEventListener('hashchange', onChange);
    return () => window.removeEventListener('hashchange', onChange);
  }, []);
  return route;
}

/** Matches `/:name/:id` against a route path. */
export function matchPath(pattern: string, path: string): Record<string, string> | null {
  const pp = pattern.split('/').filter(Boolean);
  const ap = path.split('/').filter(Boolean);
  if (pp.length !== ap.length) return null;
  const params: Record<string, string> = {};
  for (let i = 0; i < pp.length; i += 1) {
    if (pp[i].startsWith(':')) params[pp[i].slice(1)] = decodeURIComponent(ap[i]);
    else if (pp[i] !== ap[i]) return null;
  }
  return params;
}
