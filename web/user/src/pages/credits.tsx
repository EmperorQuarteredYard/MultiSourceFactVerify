/**
 * Credits and ledger (05 §1.5). The server computes the low-level and the
 * remaining-item estimate; the page never re-derives a threshold.
 */
import { useEffect, useState } from 'react';
import { useApp, errorText } from '../context';
import { Badge, Card, Empty, ErrorBanner, PageHead, Stat, fmtTime } from '../../../shared/ui/kit';

interface LedgerEntry {
  id: number;
  type: string;
  delta: number;
  balance_after: number;
  ref_type: string;
  ref_id: string;
  note: string;
  created_at: string;
}

const LEDGER_TYPES = [
  { value: '', label: '全部' },
  { value: 'consume', label: '消费' },
  { value: 'recharge', label: '充值' },
  { value: 'grant', label: '赠送' },
  { value: 'refund', label: '退款' },
];

const TYPE_BADGE: Record<string, { label: string; tone: string }> = {
  consume: { label: '消费', tone: '' },
  recharge: { label: '充值', tone: 'ok' },
  grant: { label: '赠送', tone: 'info' },
  refund: { label: '退款', tone: 'warn' },
};

export function CreditsPage() {
  const { app, balance, refreshBalance, toast } = useApp();
  const [type, setType] = useState('');
  const [from, setFrom] = useState('');
  const [to, setTo] = useState('');
  const [entries, setEntries] = useState<LedgerEntry[] | null>(null);
  const [error, setError] = useState<unknown>(null);

  async function loadLedger() {
    const q: string[] = [];
    if (type) q.push(`type=${encodeURIComponent(type)}`);
    if (from) q.push(`from=${encodeURIComponent(from)}`);
    if (to) q.push(`to=${encodeURIComponent(to)}`);
    try {
      const data = await app.client.request<{ entries: LedgerEntry[] }>(
        'GET',
        `/credits/ledger${q.length ? `?${q.join('&')}` : ''}`,
      );
      setEntries(data.entries);
      setError(null);
    } catch (err) {
      setError(err);
    }
  }

  useEffect(() => {
    void refreshBalance();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    void loadLedger();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [type, from, to]);

  const level = balance ? (balance.low_level === 'critical' ? 'danger' : balance.low_level === 'warn' ? 'warn' : '') : '';

  return (
    <>
      <PageHead title="积分与流水" sub="余额与预警级别由服务端计算，前端只负责展示（05 §1.5）" />
      <ErrorBanner error={error} />
      {balance ? (
        <>
          <div className="grid cols-3">
            <Stat label="当前余额" value={String(balance.balance)} hint="积分" />
            <Stat
              label="预警级别"
              value={
                <Badge tone={level}>
                  {balance.low_level === 'none' ? '正常' : balance.low_level === 'warn' ? '提醒' : '严重'}
                </Badge>
              }
              hint={`提醒阈值 ${balance.thresholds.warn} · 严重阈值 < ${balance.thresholds.critical_estimated}`}
            />
            <Stat label="预计可完成条目" value={String(balance.estimated_remaining_items)} hint="按默认档位单价整除" />
          </div>
          {level && (
            <div className={`banner ${level}`} style={{ marginTop: 12 }}>
              <span>{balance.low_level === 'critical' ? '余额不足一条核查，任务将被暂停。' : '余额偏低，任务可能中断。'}</span>
              <span className="spacer" />
              <a href="#/credits">充值</a>
            </div>
          )}
        </>
      ) : (
        <Card>无法读取余额</Card>
      )}

      <Card
        title="流水"
        flush
        actions={
          <div className="row">
            <label className="small muted">
              类型{' '}
              <select value={type} onChange={(e) => setType(e.target.value)} style={{ width: 'auto', display: 'inline-block' }}>
                {LEDGER_TYPES.map((t) => (
                  <option key={t.value} value={t.value}>
                    {t.label}
                  </option>
                ))}
              </select>
            </label>
            <label className="small muted">
              从{' '}
              <input
                type="date"
                value={from}
                onChange={(e) => setFrom(e.target.value)}
                style={{ width: 'auto', display: 'inline-block' }}
              />
            </label>
            <label className="small muted">
              到{' '}
              <input
                type="date"
                value={to}
                onChange={(e) => setTo(e.target.value)}
                style={{ width: 'auto', display: 'inline-block' }}
              />
            </label>
          </div>
        }
      >
        {entries === null ? (
          <div className="card-body faint small">加载中…</div>
        ) : entries.length === 0 ? (
          <Empty>该条件下没有流水</Empty>
        ) : (
          <table>
            <thead>
              <tr>
                <th>时间</th>
                <th>类型</th>
                <th className="num">数量</th>
                <th className="num">余额</th>
                <th>关联对象</th>
                <th>备注</th>
              </tr>
            </thead>
            <tbody>
              {entries.map((e) => {
                const b = TYPE_BADGE[e.type] || { label: e.type, tone: '' };
                return (
                  <tr key={e.id}>
                    <td className="small nowrap">{fmtTime(e.created_at)}</td>
                    <td>
                      <Badge tone={b.tone}>{b.label}</Badge>
                    </td>
                    <td className="num">
                      <span className={e.delta < 0 ? 'auth false' : 'auth true'}>
                        {e.delta > 0 ? '+' : ''}
                        {e.delta}
                      </span>
                    </td>
                    <td className="num">{e.balance_after}</td>
                    <td className="mono small">{e.ref_id || '—'}</td>
                    <td className="small muted">{e.note}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </Card>

      <Card title="充值">
        <p className="muted small">当前不开放支付：按钮会调用 POST /credits/recharge，并展示服务端返回的占位错误。</p>
        <div className="row">
          <button
            onClick={async () => {
              try {
                await app.client.request('POST', '/credits/recharge', { amount: 50 });
                toast('意外成功', 'ok');
              } catch (err) {
                toast(errorText(err), 'error');
              }
            }}
          >
            去充值
          </button>
        </div>
      </Card>
    </>
  );
}
