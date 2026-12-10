// 会话：access 只在内存（刷新页面即丢），refresh 与用户摘要持久化（04 §3）。
import type { MeData } from '../types/contracts';

export interface SessionState {
  accessToken: string | null;
  refreshToken: string | null;
  me: MeData | null;
}

export interface StorageLike {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

export interface SessionStore {
  get(): SessionState;
  /** 登录 / 刷新成功后写入。 */
  setAuth(patch: { accessToken?: string | null; refreshToken?: string | null; me?: Partial<MeData> | null }): void;
  setMe(me: MeData | null): void;
  clear(): void;
  subscribe(listener: () => void): () => void;
}

const STORAGE_KEY = 'msfv.session.v1';

/** localStorage 在隐私窗口 / 清站点数据后可能抛错，一律兜底为内存会话。 */
function safeStorage(): StorageLike | null {
  try {
    const s = globalThis.localStorage;
    const probe = '__msfv_probe__';
    s.setItem(probe, '1');
    s.removeItem(probe);
    return s;
  } catch {
    return null;
  }
}

export function createSessionStore(storage: StorageLike | null = safeStorage()): SessionStore {
  let state: SessionState = { accessToken: null, refreshToken: null, me: null };

  if (storage) {
    try {
      const raw = storage.getItem(STORAGE_KEY);
      if (raw) {
        const saved = JSON.parse(raw) as Partial<SessionState>;
        state.refreshToken = saved.refreshToken ?? null;
        state.me = (saved.me as MeData | null) ?? null;
      }
    } catch {
      state = { accessToken: null, refreshToken: null, me: null };
    }
  }

  const listeners = new Set<() => void>();
  const emit = () => listeners.forEach((fn) => fn());

  const persist = () => {
    if (!storage) return;
    try {
      storage.setItem(STORAGE_KEY, JSON.stringify({ refreshToken: state.refreshToken, me: state.me }));
    } catch {
      /* 存不下就算了：access 仍在内存，刷新后会要求重新登录 */
    }
  };

  return {
    get: () => state,
    setAuth(patch) {
      // me 未提供时保持原值；显式传 null 才清空（登录后由 GET /me 填充）。
      const nextMe =
        patch.me === undefined ? state.me : patch.me === null ? null : ({ ...(state.me ?? {}), ...patch.me } as MeData);
      state = {
        accessToken: patch.accessToken !== undefined ? patch.accessToken : state.accessToken,
        refreshToken: patch.refreshToken !== undefined ? patch.refreshToken : state.refreshToken,
        me: nextMe,
      };
      persist();
      emit();
    },
    setMe(me) {
      state = { ...state, me };
      persist();
      emit();
    },
    clear() {
      state = { accessToken: null, refreshToken: null, me: null };
      if (storage) {
        try {
          storage.removeItem(STORAGE_KEY);
        } catch {
          /* ignore */
        }
      }
      emit();
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}
