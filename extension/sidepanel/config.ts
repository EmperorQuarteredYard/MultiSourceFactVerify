// 拓展端配置：key 只存 chrome.storage.local（不是 sync），无 chrome 时退回 localStorage（03 §10）。
export interface ExtConfig {
  apiBase: string;
  appKey: string;
  source: 'page' | 'xlsx';
  rigor: 'full' | 'norm' | 'lite';
  queueLength: number;
  preloadSize: number;
  exportPageSize: number;
  copilot: boolean;
  autoSubmit: boolean;
  selectorsVersion: number;
}

export const DEFAULT_CONFIG: ExtConfig = {
  apiBase: 'https://api.msfv.liushang.cyou',
  appKey: '',
  source: 'page',
  rigor: 'full',
  queueLength: 20,
  preloadSize: 3,
  exportPageSize: 2000,
  copilot: true,
  autoSubmit: false,
  selectorsVersion: 5,
};

const KEY = 'msfv.ext.config.v1';

function hasChromeStorage() {
  return typeof chrome !== 'undefined' && Boolean(chrome.storage?.local);
}

export async function loadConfig(): Promise<ExtConfig> {
  try {
    if (hasChromeStorage()) {
      const got = await chrome.storage.local.get(KEY);
      return { ...DEFAULT_CONFIG, ...(got?.[KEY] ?? {}) };
    }
    const raw = globalThis.localStorage?.getItem(KEY);
    return raw ? { ...DEFAULT_CONFIG, ...JSON.parse(raw) } : { ...DEFAULT_CONFIG };
  } catch {
    return { ...DEFAULT_CONFIG };
  }
}

export async function saveConfig(config: ExtConfig): Promise<void> {
  try {
    if (hasChromeStorage()) {
      await chrome.storage.local.set({ [KEY]: config });
      return;
    }
    globalThis.localStorage?.setItem(KEY, JSON.stringify(config));
  } catch {
    /* 存不下就只用内存态 */
  }
}

export async function clearLocalData(): Promise<void> {
  try {
    if (hasChromeStorage()) {
      await chrome.storage.local.clear();
      return;
    }
    globalThis.localStorage?.clear();
  } catch {
    /* ignore */
  }
}
