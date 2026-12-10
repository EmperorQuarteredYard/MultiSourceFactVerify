import { useState } from 'react';
import { useAction, useApiQuery, useApp } from '../../shared/ui/context';
import { Badge, Card, DefinitionList, ErrorNote, Field, Loading, Stat } from '../../shared/ui/components';

export function BillingPage() {
  const app = useApp();
  const [date, setDate] = useState('');
  const [userId, setUserId] = useState('');
  const [credits, setCredits] = useState(10);
  const [reason, setReason] = useState('');
  const reconcile = useApiQuery(() => app.api.admin.reconcile(date || undefined), [date]);
  const grant = useAction();
  const r = reconcile.data;
  const missing = (r as { missing_charge?: number[] } | null)?.missing_charge ?? [];

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>计费与对账</h1>
          <p className="page-sub">每日对账：流水汇总 = 用户余额之和；漏扣以 task_cost_logs 为准，人工补扣并写审计，不追溯改流水。</p>
        </div>
        <label className="inline-actions">
          <span className="muted">日期</span>
          <input type="date" value={date} onChange={(e) => setDate(e.target.value)} style={{ width: 150 }} />
        </label>
      </div>

      {reconcile.loading && <Loading />}
      {reconcile.error && <ErrorNote>{reconcile.error}</ErrorNote>}
      {r && (
        <>
          <div className="stat-row">
            <Stat label="对账状态" value={r.balanced ? <Badge tone="good">平账</Badge> : <Badge tone="bad">有差异</Badge>} hint={r.date} />
            <Stat label="流水合计" value={r.ledger_sum} />
            <Stat label="余额合计" value={r.users_balance_sum} />
            <Stat label="消费记录 / 计费任务" value={`${r.consume_records} / ${r.charged_annotation_tasks}`} />
          </div>

          <Card title="差异与漏扣">
            {missing.length === 0 ? (
              <p className="muted" style={{ margin: 0 }}>
                当天没有「产生成本但未扣费」的标注任务。
              </p>
            ) : (
              <p style={{ margin: 0 }}>漏扣标注任务：<span className="mono">{missing.join(', ')}</span></p>
            )}
            <p className="field-hint">当前实现未返回 notes 字段；差异原因需要结合审计与错误事件人工判断。</p>
          </Card>
        </>
      )}

      <Card title="赠送积分">
        <form
          className="form-row"
          style={{ alignItems: 'end' }}
          onSubmit={(e) => {
            e.preventDefault();
            grant.run(() => app.api.admin.grantCredits({ user_id: userId.trim(), credits, reason: reason.trim() }));
          }}
        >
          <Field label="用户 user_id" hint="可从「用户」页复制">
            <input type="text" value={userId} onChange={(e) => setUserId(e.target.value)} placeholder="u_…" required />
          </Field>
          <Field label="积分" hint="单次 1–10000">
            <input type="number" min={1} max={10000} value={credits} onChange={(e) => setCredits(Number(e.target.value))} />
          </Field>
          <Field label="原因" hint="写审计">
            <input type="text" value={reason} onChange={(e) => setReason(e.target.value)} required />
          </Field>
          <div className="field">
            <button type="submit" className="btn" disabled={grant.pending || !userId.trim() || !reason.trim()}>
              赠送
            </button>
          </div>
        </form>
        {grant.error && <ErrorNote>{grant.error}</ErrorNote>}
        {grant.pending ? null : null}
        <DefinitionList items={[{ term: '口径', value: '1 元 = 10 积分；赠送写 credit_ledger（grant）与审计。' }]} />
      </Card>
    </div>
  );
}
