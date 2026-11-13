/**
 * Admin console shell (05 §2, ADR-039).
 *
 * Same login endpoint as the user site; access is decided by `GET /me`'s `role`.
 * The console deliberately shows what the user DTO strips — argument, provider,
 * prompt_version, detail (05 §2.9) — which is why it has its own provider.
 */
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { createAppClient } from '../../shared/api/app';
import type { ApiError } from '../../shared/api/errors';
import { ToastHost, type ToastItem } from '../../shared/ui/kit';

export interface AdminMe {
  user_id: string;
  email: string;
  authority: string;
  role?: string;
  rigors: string[];
}

const SESSION_KEY = 'msfv.admin.session';
const ME_KEY = 'msfv.admin.me';

interface AdminState {
  app: ReturnType<typeof createAppClient>;
  me: AdminMe | null;
  setMe(me: AdminMe | null): void;
  toast(message: string, tone?: string): void;
  toasts: ToastItem[];
  logout(): void;
}

const Ctx = createContext<AdminState | null>(null);

export function useAdmin(): AdminState {
  const v = useContext(Ctx);
  if (!v) throw new Error('useAdmin must be used inside <AdminProvider>');
  return v;
}

export function adminErrorText(err: unknown): string {
  const e = err as ApiError;
  return `${e?.code ? `${e.code} · ` : ''}${e?.message || String(err)}`;
}

function readJson<T>(key: string): T | null {
  if (typeof localStorage === 'undefined') return null;
  const raw = localStorage.getItem(key);
  if (!raw) return null;
  try {
    return JSON.parse(raw) as T;
  } catch {
    localStorage.removeItem(key);
    return null;
  }
}

export function AdminProvider({ children }: { children: ReactNode }) {
  const app = useMemo(() => createAppClient({ log: (line) => import.meta.env.DEV && console.debug(`[mock-admin] ${line}`) }), []);
  const [me, setMeState] = useState<AdminMe | null>(() => readJson<AdminMe>(ME_KEY));
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const seq = useRef(0);

  useEffect(() => {
    const session = readJson<{ access_token: string; refresh_token: string }>(SESSION_KEY);
    if (session) app.session.set('session', session as never);
  }, [app]);

  const setMe = useCallback((next: AdminMe | null) => {
    setMeState(next);
    if (typeof localStorage === 'undefined') return;
    if (next) localStorage.setItem(ME_KEY, JSON.stringify(next));
    else localStorage.removeItem(ME_KEY);
  }, []);

  const persistSession = useCallback(() => {
    if (typeof localStorage === 'undefined') return;
    const s = app.session.get('session') as { access_token: string; refresh_token: string } | undefined;
    if (s) localStorage.setItem(SESSION_KEY, JSON.stringify(s));
    else localStorage.removeItem(SESSION_KEY);
  }, [app]);

  useEffect(() => app.session.subscribe(persistSession), [app, persistSession]);

  const toast = useCallback((message: string, tone = '') => {
    seq.current += 1;
    const id = seq.current;
    setToasts((prev) => [...prev, { id, message, tone }]);
    setTimeout(() => setToasts((prev) => prev.filter((t) => t.id !== id)), 3500);
  }, []);

  const logout = useCallback(() => {
    app.client.clearSession();
    setMe(null);
    location.hash = '#/login';
  }, [app, setMe]);

  return (
    <Ctx.Provider value={{ app, me, setMe, toast, toasts, logout }}>
      {children}
      <ToastHost items={toasts} />
    </Ctx.Provider>
  );
}
