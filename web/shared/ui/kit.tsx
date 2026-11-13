/**
 * Shared UI kit for the three front-ends (ADR-045).
 *
 * These components carry the display rules the design doc pins, so each page
 * cannot re-implement them differently:
 *
 *   - 05 §1.6: only the four user states are ever shown; internal statuses never
 *     reach the UI.
 *   - B3 / B8: authority is a display attribute, never a filter.
 *   - 03 §4.5: an evidence tone always carries a label next to its colour.
 */
import { useEffect, useRef, useState, type ReactNode } from 'react';
import type { ApiError } from '../api/errors';

// ---- Formatting ---------------------------------------------------------

export function fmtTime(iso?: string | null): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

export function fmtDate(iso?: string | null): string {
  return fmtTime(iso).slice(0, 10);
}

export function fmtNum(n: number | undefined | null): string {
  return typeof n === 'number' ? n.toLocaleString('zh-CN') : '—';
}

export function fmtPct(v: number | undefined, digits = 1): string {
  return typeof v === 'number' ? `${(v * 100).toFixed(digits)}%` : '—';
}

export function relTime(iso?: string | null): string {
  if (!iso) return '—';
  const then = new Date(iso).getTime();
  if (Number.isNaN(then)) return iso;
  const diff = Date.now() - then;
  if (diff < 60_000) return '刚刚';
  if (diff < 3_600_000) return `${Math.floor(diff / 60_000)} 分钟前`;
  if (diff < 86_400_000) return `${Math.floor(diff / 3_600_000)} 小时前`;
  return `${Math.floor(diff / 86_400_000)} 天前`;
}

// ---- Domain labels ------------------------------------------------------

/** 05 §1.6 user-state mapping. */
export type UserStateKey = 'processing' | 'pending' | 'done' | 'archived';

export const STATE_LABEL: Record<UserStateKey, string> = {
  processing: '处理中',
  pending: '待处理',
  done: '已完成',
  archived: '已归档',
};

const STATE_TONE: Record<UserStateKey, string> = {
  processing: 'info',
  pending: 'warn',
  done: 'ok',
  archived: '',
};

const INTERNAL_TO_USER: Record<string, UserStateKey> = {
  queued: 'processing',
  verifying: 'processing',
  retry_wait: 'processing',
  blocked: 'pending',
  failed: 'pending',
  editing: 'pending',
  ready: 'done',
  confirmed: 'done',
  submitted: 'done',
  archived: 'archived',
};

/** Maps an internal status to the only thing the user may see. */
export function userStateOf(item: { state?: string; status?: string }): UserStateKey {
  if (item.state && item.state in STATE_LABEL) return item.state as UserStateKey;
  return (item.status && INTERNAL_TO_USER[item.status]) || 'pending';
}

export const ADOPTION_LABEL: Record<string, string> = {
  adopt: '采纳',
  rewrite: '改写',
  undetermined: '无法确定',
  no_need: '无需查证',
  ambiguous: '语义不明',
};

export const TASK_STATUS_LABEL: Record<string, string> = {
  created: '已创建',
  running: '运行中',
  paused: '已暂停',
  cancelling: '停止中',
  cancelled: '已停止',
  completed: '已完成',
};

export const RIGOR_LABEL: Record<string, string> = { full: '严谨', norm: '标准', lite: '简洁' };

// ---- Primitives ---------------------------------------------------------

export function Badge({ tone, children }: { tone?: string; children: ReactNode }) {
  return <span className={`badge ${tone || ''}`}>{children}</span>;
}

export function StateBadge({ item }: { item: { state?: string; status?: string } }) {
  const s = userStateOf(item);
  return <Badge tone={STATE_TONE[s]}>{STATE_LABEL[s]}</Badge>;
}

export function AdoptionBadge({ value }: { value?: string }) {
  if (!value) return <span className="faint">—</span>;
  const tone = value === 'adopt' ? 'ok' : value === 'rewrite' ? 'info' : value === 'undetermined' ? 'warn' : '';
  return <Badge tone={tone}>{ADOPTION_LABEL[value] || value}</Badge>;
}

export function TaskBadge({ status }: { status: string }) {
  const tone =
    status === 'running' ? 'info' : status === 'completed' ? 'ok' : status === 'paused' || status === 'cancelling' ? 'warn' : '';
  return <Badge tone={tone}>{TASK_STATUS_LABEL[status] || status}</Badge>;
}

export function Card({ title, actions, children, flush }: { title?: ReactNode; actions?: ReactNode; children: ReactNode; flush?: boolean }) {
  if (flush) {
    return (
      <div className="card flush">
        {(title || actions) && (
          <div className="card-head">
            {title && <h2>{title}</h2>}
            <span className="spacer" />
            {actions}
          </div>
        )}
        {children}
      </div>
    );
  }
  return (
    <div className="card">
      {(title || actions) && (
        <div className="row" style={{ marginBottom: 10 }}>
          {title && <h2 style={{ margin: 0 }}>{title}</h2>}
          <span className="spacer" />
          {actions}
        </div>
      )}
      {children}
    </div>
  );
}

export function Stat({ label, value, hint }: { label: string; value: ReactNode; hint?: string }) {
  return (
    <div className="stat">
      <div className="label">{label}</div>
      <div className="value">{value}</div>
      {hint && <div className="hint">{hint}</div>}
    </div>
  );
}

export function PageHead({ title, sub }: { title: ReactNode; sub?: ReactNode }) {
  return (
    <div className="page-head">
      <h1>{title}</h1>
      {sub ? <span className="sub">{sub}</span> : null}
    </div>
  );
}

export function Empty({ children }: { children: ReactNode }) {
  return <div className="table-empty">{children}</div>;
}

export function ErrorBanner({ error }: { error: unknown }) {
  if (!error) return null;
  const e = error as ApiError;
  const text = e?.message || String(error);
  return (
    <div className="banner danger">
      {e?.code ? <strong>{e.code}</strong> : null} <span>{text}</span>
    </div>
  );
}

// ---- Dialogs and toasts -------------------------------------------------

export interface ConfirmOptions {
  title: string;
  message: ReactNode;
  okLabel?: string;
  danger?: boolean;
}

/**
 * Promise-based confirm dialog without the DOM plumbing of `ui.confirmDialog`.
 *
 * Usage:
 *   const { confirm, dialog } = useConfirmDialog();
 *   ... <button onClick={async () => { if (await confirm({title, message})) ... }} />
 *   ... {dialog}
 */
export function useConfirmDialog(): {
  confirm: (options: ConfirmOptions) => Promise<boolean>;
  dialog: ReactNode;
} {
  const [options, setOptions] = useState<ConfirmOptions | null>(null);
  const resolver = useRef<((ok: boolean) => void) | null>(null);

  const confirm = (o: ConfirmOptions) =>
    new Promise<boolean>((resolve) => {
      resolver.current = resolve;
      setOptions(o);
    });

  const settle = (ok: boolean) => {
    resolver.current?.(ok);
    resolver.current = null;
    setOptions(null);
  };

  const dialog = options ? (
    <Modal title={options.title} onClose={() => settle(false)}>
      <div className="dlg-body">
        <p>{options.message}</p>
      </div>
      <div className="dlg-foot">
        <button onClick={() => settle(false)}>取消</button>
        <button className={options.danger === false ? 'primary' : 'primary'} onClick={() => settle(true)}>
          {options.okLabel || '确定'}
        </button>
      </div>
    </Modal>
  ) : null;

  return { confirm, dialog };
}

/** A modal built on the native <dialog>, matching the legacy dialog styling. */
export function Modal({ title, children, onClose }: { title: ReactNode; children: ReactNode; onClose: () => void }) {
  const ref = useRef<HTMLDialogElement | null>(null);
  useEffect(() => {
    const dlg = ref.current;
    if (dlg && !dlg.open) dlg.showModal();
  }, []);
  return (
    <dialog ref={ref} onClose={onClose} onCancel={(e) => { e.preventDefault(); onClose(); }}>
      <div className="dlg-head">{title}</div>
      {children}
    </dialog>
  );
}

/** One toast line; `tone` is ok / error / info. */
export interface ToastItem {
  id: number;
  message: string;
  tone: string;
}

export function ToastHost({ items }: { items: ToastItem[] }) {
  return (
    <div className="toast-host">
      {items.map((t) => (
        <div key={t.id} className={`toast ${t.tone || ''}`}>
          {t.message}
        </div>
      ))}
    </div>
  );
}
