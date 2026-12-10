// 与 background / page-process 的通信桥（03 §2.2）；无 chrome 时用内置样例页做演示。
import { envelope } from '../src/broker.js';

export interface PageRead {
  batchId: string | null;
  candidates?: Array<{ id: string; source: string }>;
  factId: string | null;
  text: string | null;
  query?: string | null;
  ready: boolean;
  error?: string;
}

export interface WriteInput {
  adoptionStatus: string;
  rewrittenText: string;
  explanation: string;
  evidenceLinks: string[];
}

export interface WriteResult {
  ok: boolean;
  failed: string[];
}

export interface SubmitResult {
  clicked: boolean;
  accepted: boolean;
  reason?: string | null;
}

export interface PageBridge {
  demo: boolean;
  read(): Promise<PageRead>;
  write(result: WriteInput): Promise<WriteResult>;
  submit(action: 'continue' | 'stop'): Promise<SubmitResult>;
  judge(rawKeyTexts: string[]): Promise<{ hits: boolean[]; hitResult: string; title: string; snippet: string }>;
  proxy?(init: { method: string; path: string; body?: unknown; apiKey: string }): Promise<{ status: number; body: unknown }>;
}

export function chromeAvailable() {
  return typeof chrome !== 'undefined' && Boolean(chrome.runtime?.id);
}

function brokerCall<T>(channel: 'page' | 'probe' | 'tabs' | 'net', payload: Record<string, unknown>): Promise<T> {
  const reqId = `sp_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`;
  const msg = envelope('cmd', channel, payload, { reqId, source: 'sidepanel' });
  return new Promise((resolve, reject) => {
    chrome.runtime.sendMessage(msg, (res) => {
      const lastError = chrome.runtime.lastError;
      if (lastError) {
        reject(new Error(lastError.message ?? '扩展通信失败'));
        return;
      }
      const payloadOut = res?.payload;
      if (payloadOut?.error) {
        reject(new Error(String(payloadOut.error)));
        return;
      }
      resolve(payloadOut as T);
    });
  });
}

/** 有 chrome 时走真实 content script；否则用内置样例，便于在浏览器里预览 sidepanel。 */
export function createPageBridge(): PageBridge {
  if (chromeAvailable()) {
    return {
      demo: false,
      read: () => brokerCall<PageRead>('page', { action: 'read' }),
      write: (result) => brokerCall<WriteResult>('page', { action: 'write', result }),
      submit: (submitAction) => brokerCall<SubmitResult>('page', { action: 'submit', submitAction }),
      judge: (rawKeyTexts) => brokerCall('page', { action: 'judge', rawKeyTexts }),
      proxy: (init) => brokerCall('net', init),
    };
  }
  return createDemoBridge();
}

function createDemoBridge(): PageBridge {
  let index = 0;
  const tasks = [
    { factId: 'N0021', text: '公司于 1999 年成立于深圳' },
    { factId: 'N0022', text: '该市 2024 年 GDP 增速为 7.8%' },
  ];
  const state = { adoption: '', explanation: '', links: '' };
  return {
    demo: true,
    async read() {
      const task = tasks[index];
      return { batchId: 'batch38', factId: task.factId, text: task.text, query: '演示查询', ready: true };
    },
    async write(result) {
      state.adoption = result.adoptionStatus;
      state.explanation = result.explanation;
      state.links = result.evidenceLinks.join('\n');
      return { ok: true, failed: [] };
    },
    async submit() {
      await new Promise((r) => setTimeout(r, 120));
      index = Math.min(index + 1, tasks.length - 1);
      return { clicked: true, accepted: true, reason: null };
    },
    async judge(rawKeyTexts) {
      return { hits: rawKeyTexts.map(() => true), hitResult: rawKeyTexts.length ? 'all' : 'n/a', title: '演示页', snippet: '成立于 1999 年' };
    },
  };
}
