import { useState, type ReactNode } from 'react';

export function Card({ title, actions, children, className = '' }: { title?: ReactNode; actions?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section className={`card ${className}`.trim()}>
      {(title || actions) && (
        <header className="card-head">
          {title && <h2>{title}</h2>}
          {actions && <div className="card-actions">{actions}</div>}
        </header>
      )}
      {children}
    </section>
  );
}

export function Banner({ kind = 'info', children, action }: { kind?: 'info' | 'warn' | 'critical' | 'error'; children: ReactNode; action?: ReactNode }) {
  return (
    <div className={`banner banner-${kind}`} role={kind === 'critical' || kind === 'error' ? 'alert' : 'status'}>
      <div>{children}</div>
      {action && <div className="banner-action">{action}</div>}
    </div>
  );
}

export type Tone = 'neutral' | 'signal' | 'good' | 'warn' | 'bad' | 'muted';

export function Badge({ tone = 'neutral', children }: { tone?: Tone; children: ReactNode }) {
  return <span className={`badge badge-${tone}`}>{children}</span>;
}

/** 结论戳：界面里唯一“盖在记录上”的视觉元素。 */
export function Stamp({ tone = 'muted', children }: { tone?: Tone; children: ReactNode }) {
  return <span className={`stamp stamp-${tone}`}>{children}</span>;
}

export function Field({ label, hint, error, children }: { label: string; hint?: string; error?: string; children: ReactNode }) {
  return (
    <label className="field">
      <span className="field-label">{label}</span>
      {children}
      {hint && !error && <span className="field-hint">{hint}</span>}
      {error && <span className="field-error">{error}</span>}
    </label>
  );
}

export interface Column<T> {
  key: string;
  title: string;
  render: (row: T) => ReactNode;
  width?: string;
  numeric?: boolean;
}

export function DataTable<T>({
  columns,
  rows,
  empty = '暂无数据',
  getKey,
}: {
  columns: Array<Column<T>>;
  rows: T[];
  empty?: ReactNode;
  getKey: (row: T, index: number) => string;
}) {
  if (!rows.length) return <Empty>{empty}</Empty>;
  return (
    <div className="table-wrap">
      <table className="table">
        <thead>
          <tr>
            {columns.map((c) => (
              <th key={c.key} style={c.width ? { width: c.width } : undefined} className={c.numeric ? 'num' : undefined}>
                {c.title}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={getKey(row, i)}>
              {columns.map((c) => (
                <td key={c.key} className={c.numeric ? 'num' : undefined}>
                  {c.render(row)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function Pager({ hasMore, onMore, onReset, busy }: { hasMore: boolean; onMore: () => void; onReset: () => void; busy?: boolean }) {
  if (!hasMore) return null;
  return (
    <div className="pager">
      <button type="button" className="btn btn-ghost" onClick={onReset} disabled={busy}>
        回到第一页
      </button>
      <button type="button" className="btn" onClick={onMore} disabled={busy}>
        加载下一页
      </button>
    </div>
  );
}

export function Empty({ children }: { children: ReactNode }) {
  return <div className="empty">{children}</div>;
}

export function ErrorNote({ children }: { children: ReactNode }) {
  return (
    <p className="error-note" role="alert">
      {children}
    </p>
  );
}

export function Loading({ label = '加载中…' }: { label?: string }) {
  return <p className="loading">{label}</p>;
}

/** 危险操作：点一次变成确认态，再点才执行（05 §12）。 */
export function ConfirmButton({
  children,
  confirmLabel = '确认执行',
  onConfirm,
  disabled,
}: {
  children: ReactNode;
  confirmLabel?: string;
  onConfirm: () => void | Promise<void>;
  disabled?: boolean;
}) {
  const [arming, setArming] = useState(false);
  const [busy, setBusy] = useState(false);
  if (!arming) {
    return (
      <button type="button" className="btn btn-danger-ghost" disabled={disabled} onClick={() => setArming(true)}>
        {children}
      </button>
    );
  }
  return (
    <span className="confirm-inline">
      <button
        type="button"
        className="btn btn-danger"
        disabled={busy}
        onClick={async () => {
          setBusy(true);
          try {
            await onConfirm();
          } finally {
            setBusy(false);
            setArming(false);
          }
        }}
      >
        {confirmLabel}
      </button>
      <button type="button" className="btn btn-ghost" onClick={() => setArming(false)} disabled={busy}>
        取消
      </button>
    </span>
  );
}

export function CopyButton({ text, label = '复制' }: { text: string; label?: string }) {
  const [done, setDone] = useState(false);
  return (
    <button
      type="button"
      className="btn btn-ghost"
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(text);
          setDone(true);
          setTimeout(() => setDone(false), 1500);
        } catch {
          setDone(false);
        }
      }}
    >
      {done ? '已复制' : label}
    </button>
  );
}

export function Stat({ label, value, hint }: { label: string; value: ReactNode; hint?: string }) {
  return (
    <div className="stat">
      <span className="stat-label">{label}</span>
      <span className="stat-value">{value}</span>
      {hint && <span className="stat-hint">{hint}</span>}
    </div>
  );
}

export function DefinitionList({ items }: { items: Array<{ term: string; value: ReactNode }> }) {
  return (
    <dl className="defs">
      {items.map((item) => (
        <div key={item.term} className="defs-row">
          <dt>{item.term}</dt>
          <dd>{item.value}</dd>
        </div>
      ))}
    </dl>
  );
}
