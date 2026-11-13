/**
 * App-wide context: one client, one session store, one toast queue, one `me`.
 *
 * The session lives in localStorage so a reload keeps the login; the demo guide
 * in `docs/handoff.md` relies on that to reproduce bugs.
 */
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { createAppClient, type AppClient } from '../../shared/api/app';
import type { Session } from '../../shared/api/transport';
import type { ToastItem } from '../../shared/ui/kit';
import { ApiError } from '../../shared/api/errors';

export interface Me {
  user_id: string;
  email: string;
  authority: string;
  registered_via: string;
  rigors: string[];
  role?: string;
  credits?: number;
  preferences?: Record<string, unknown>;
}

export interface Balance {
  balance: number;
  low_level: 'none' | 'warn' | 'critical';
  estimated_remaining_items: number;
  thresholds: { warn: number; critical_estimated: number };
}

const SESSION_KEY = 'msfv.user.session';
const ME_KEY = 'msfv.user.me';

interface AppState {
  app: AppClient;
  me: Me | null;
  balance: Balance | null;
  setMe(me: Me | null): void;
  refreshMe(): Promise<Me | null>;
  refreshBalance(): Promise<Balance | null>;
  toast(message: string, tone?: string): void;
  toasts: ToastItem[];
  logout(): void;
}

const Ctx = createContext<AppState | null>(null);

export function useApp(): AppState {
  const v = useContext(Ctx);
  if (!v) throw new Error('useApp must be used inside <AppProvider>');
  return v;
}

/** Formats any caught error the way every screen shows it. */
export function errorText(err: unknown): string {
  const e = err as ApiError;
  if (e instanceof ApiError) return `${e.code ? `${e.code} · ` : ''}${e.message}`;
  return err instanceof Error ? err.message : String(err);
}

export function AppProvider({ children }: { children: ReactNode }) {
  const app = useMemo(() => {
    const client = createAppClient({ log: (line) => import.meta.env.DEV && console.debug(`[mock] ${line}`) });
    if (typeof localStorage !== 'undefined') {
      const raw = localStorage.getItem(SESSION_KEY);
      if (raw) {
        try {
          client.session.set('session', JSON.parse(raw) as never);
        } catch {
          localStorage.removeItem(SESSION_KEY);
        }
      }
      const cachedMe = localStorage.getItem(ME_KEY);
      if (cachedMe) {
        try {
          client.session.set('me', JSON.parse(cachedMe) as never);
        } catch {
          localStorage.removeItem(ME_KEY);
        }
      }
    }
    return client;
  }, []);

  const [me, setMeState] = useState<Me | null>(() => (app.session.get('me') as Me) || null);
  const [balance, setBalance] = useState<Balance | null>(null);
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const seq = useRef(0);

  // Persist the session whenever it changes.
  useEffect(() => {
    return app.session.subscribe(() => {
      const s = app.session.get('session') as Session | undefined;
      if (typeof localStorage === 'undefined') return;
      if (s) localStorage.setItem(SESSION_KEY, JSON.stringify(s));
      else localStorage.removeItem(SESSION_KEY);
    });
  }, [app]);

  const toast = useCallback((message: string, tone = '') => {
    seq.current += 1;
    const id = seq.current;
    setToasts((prev) => [...prev, { id, message, tone }]);
    setTimeout(() => setToasts((prev) => prev.filter((t) => t.id !== id)), 3500);
  }, []);

  const setMe = useCallback(
    (next: Me | null) => {
      setMeState(next);
      if (typeof localStorage === 'undefined') return;
      if (next) localStorage.setItem(ME_KEY, JSON.stringify(next));
      else localStorage.removeItem(ME_KEY);
    },
    [],
  );

  const refreshMe = useCallback(async () => {
    if (!app.client.token() && !app.client.mode.includes('demo')) return null;
    try {
      const got = await app.client.request<Me>('GET', '/me');
      setMe(got);
      return got;
    } catch (err) {
      if ((err as ApiError).status === 401) setMe(null);
      return null;
    }
  }, [app, setMe]);

  const refreshBalance = useCallback(async () => {
    if (!app.client.token()) return null;
    try {
      const got = await app.client.request<Balance>('GET', '/credits/balance');
      setBalance(got);
      return got;
    } catch {
      return null;
    }
  }, [app]);

  const logout = useCallback(() => {
    app.client.clearSession();
    setMe(null);
    setBalance(null);
    location.hash = '#/login';
  }, [app, setMe]);

  const value: AppState = { app, me, balance, setMe, refreshMe, refreshBalance, toast, toasts, logout };
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}
