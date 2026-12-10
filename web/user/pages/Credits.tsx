import { useState } from 'react';
import type { QueryResult } from '../../shared/ui/context';
import { useAction, useApiQuery, useApp } from '../../shared/ui/context';
import { Badge, Card, DataTable, ErrorNote, Field, Loading, Pager, Stat } from '../../shared/ui/components';
import { formatDateTime } from '../../shared/ui/format';
import { LEDGER_TYPE_LABELS, LOW_LEVEL_LABELS, ledgerTypeLabel } from '../../shared/domain/labels';
import { useRoute, useSetQuery } from '../../shared/ui/router';
import type { ApiData } from '../../shared/types/contracts';

type Balance = ApiData['GET /api/v1/credits/balance'];
type LedgerItem = ApiData['GET /api/v1/credits/ledger']['items'][number];
type ConsumeItem = ApiData['GET /api/v1/credits/consume']['items'][number];

const TYPES = ['', 'recharge', 'consume', 'grant', 'refund'];

export function CreditsPage({ balance }: { balance: QueryResult<Balance | null> }) {
  const app = useApp();
  const route = useRoute();
  const setQuery = useSetQuery();
  const type = route.query.get('type') ?? '';
  const from = route.query.get('from') ?? '';
  const to = route.query.get('to') ?? '';
  const lcursor = route.query.get('lcursor') ?? undefined;
  const ccursor = route.query.get('ccursor') ?? undefined;

  const ledger = useApiQuery(
    () => app.api.credits.ledger({ type: type || undefined, from: from || undefined, to: to || undefined, cursor: lcursor }),
    [type, from, to, lcursor],
  );
  const consume = useApiQuery(
    () => app.api.credits.consume({ from: from || undefined, to: to || undefined, cursor: ccursor }),
    [from, to, ccursor],
  );

  const [amount, setAmount] = useState(10);
  const recharge = useAction();

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>积分与流水</h1>
          <p className="page-sub">余额以账户为准，流水用于追溯与对账。1 元 = 10 积分；失败与重试不计费。</p>
        </div>
      </div>

      <div className="stat-row">
        <Stat label="当前余额" value={balance.data?.balance ?? '—'} hint={LOW_LEVEL_LABELS[balance.data?.low_level ?? 'none'] ?? '正常'} />
        <Stat label="可完成标注任务" value={balance.data?.estimated_remaining_tasks ?? '—'} />
        <Stat label="提醒阈值" value={balance.data?.thresholds.warn ?? '未启用'} hint="可在设置中按积分绝对值覆写" />
      </div>

      <Card title="充值">
        <form
          className="form-row"
          style={{ alignItems: 'end' }}
          onSubmit={(e) => {
            e.preventDefault();
            recharge.run(() => app.api.credits.recharge(amount));
          }}
        >
          <Field label="充值金额（元）" hint={`到账 ${amount * 10} 积分`}>
            <input type="number" min={1} step={1} value={amount} onChange={(e) => setAmount(Number(e.target.value))} />
          </Field>
          <div className="field">
            <button className="btn" type="submit" disabled={recharge.pending || amount < 1}>
              {recharge.pending ? '下单中…' : '创建充值订单'}
            </button>
          </div>
        </form>
        {recharge.error && <ErrorNote>{recharge.error}</ErrorNote>}
        <p className="field-hint">支付通道接入前，充值接口会返回「通道未开放」；积分可由管理员赠送。</p>
      </Card>

      <Card
        title="筛选"
        actions={
          <div className="inline-actions">
            <span className="muted">流水类型</span>
            <select value={type} onChange={(e) => setQuery({ type: e.target.value, lcursor: null })} style={{ width: 130 }}>
              {TYPES.map((t) => (
                <option key={t || 'all'} value={t}>
                  {t ? LEDGER_TYPE_LABELS[t] : '全部'}
                </option>
              ))}
            </select>
          </div>
        }
      >
        <div className="form-row">
          <Field label="开始日期">
            <input type="date" value={from} onChange={(e) => setQuery({ from: e.target.value, lcursor: null, ccursor: null })} />
          </Field>
          <Field label="结束日期">
            <input type="date" value={to} onChange={(e) => setQuery({ to: e.target.value, lcursor: null, ccursor: null })} />
          </Field>
        </div>
        <p className="field-hint">日期按 UTC 解释，与服务端一致。</p>
      </Card>

      <Card title="积分流水">
        {ledger.loading && <Loading />}
        {ledger.error && <ErrorNote>{ledger.error}</ErrorNote>}
        {ledger.data && (
          <>
            <DataTable<LedgerItem>
              rows={ledger.data.items}
              getKey={(row) => String(row.id)}
              empty="这段时间没有流水。"
              columns={[
                { key: 'time', title: '时间', render: (row) => <span className="nowrap">{formatDateTime(row.created_at)}</span> },
                { key: 'type', title: '类型', render: (row) => <Badge tone={row.type === 'consume' ? 'neutral' : 'good'}>{ledgerTypeLabel(row.type)}</Badge> },
                { key: 'delta', title: '变动', numeric: true, render: (row) => <span style={{ color: row.delta < 0 ? 'var(--ink)' : 'var(--good)' }}>{row.delta > 0 ? `+${row.delta}` : row.delta}</span> },
                { key: 'after', title: '变动后余额', numeric: true, render: (row) => row.balance_after },
                { key: 'ref', title: '关联', render: (row) => <span className="mono">{row.ref_type}:{row.ref_id}</span> },
              ]}
            />
            <Pager
              hasMore={Boolean(ledger.data.next_cursor)}
              busy={ledger.loading}
              onMore={() => setQuery({ lcursor: ledger.data?.next_cursor })}
              onReset={() => setQuery({ lcursor: null })}
            />
          </>
        )}
      </Card>

      <Card title="消费明细">
        {consume.loading && <Loading />}
        {consume.error && <ErrorNote>{consume.error}</ErrorNote>}
        {consume.data && (
          <>
            <p className="muted" style={{ marginTop: 0 }}>
              本页合计 {consume.data.summary.units} 积分 / {consume.data.summary.annotation_tasks} 条标注任务
            </p>
            <DataTable<ConsumeItem>
              rows={consume.data.items}
              getKey={(row) => String(row.id)}
              empty="这段时间没有消费记录。"
              columns={[
                { key: 'time', title: '时间', render: (row) => <span className="nowrap">{formatDateTime(row.created_at)}</span> },
                { key: 'batch', title: '批次', render: (row) => row.batch_id },
                { key: 'fact', title: '编号', render: (row) => <span className="mono">{row.fact_id}</span> },
                { key: 'rigor', title: '档位', render: (row) => row.rigor },
                { key: 'units', title: '积分', numeric: true, render: (row) => row.units },
                { key: 'attempt', title: 'attempt', numeric: true, render: (row) => row.attempt },
              ]}
            />
            <Pager
              hasMore={Boolean(consume.data.next_cursor)}
              busy={consume.loading}
              onMore={() => setQuery({ ccursor: consume.data?.next_cursor })}
              onReset={() => setQuery({ ccursor: null })}
            />
          </>
        )}
      </Card>
    </div>
  );
}
