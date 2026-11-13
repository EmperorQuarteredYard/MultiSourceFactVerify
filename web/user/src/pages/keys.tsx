/**
 * Key management (05 §1.3). The full key exists in the UI exactly once, on
 * creation; afterwards only the prefix + mask is available.
 */
import { useEffect, useState } from 'react';
import { useApp, errorText } from '../context';
import { Badge, Card, Empty, ErrorBanner, PageHead, Modal, useConfirmDialog, fmtTime, relTime, StateBadge } from '../../../shared/ui/kit';
import { navigate } from '../router';

interface KeyRow {
  id: string;
  key_prefix: string;
  note: string;
  status: string;
  created_at: string;
  last_used_at: string | null;
}

interface CreatedKey extends KeyRow {
  key: string;
}

export function KeysPage() {
  const { app, toast } = useApp();
  const [keys, setKeys] = useState<KeyRow[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [creating, setCreating] = useState(false);
  const [note, setNote] = useState('');
  const [created, setCreated] = useState<CreatedKey | null>(null);
  const { confirm, dialog } = useConfirmDialog();

  async function load() {
    try {
      const data = await app.client.request<{ keys: KeyRow[] }>('GET', '/keys');
      setKeys(data.keys);
      setError(null);
    } catch (err) {
      setError(err);
    }
  }

  useEffect(() => {
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [app]);

  async function create() {
    try {
      const res = await app.client.request<CreatedKey>('POST', '/keys', { note });
      setCreated(res);
      setCreating(false);
      setNote('');
      await load();
    } catch (err) {
      toast(errorText(err), 'error');
    }
  }

  async function disable(k: KeyRow) {
    const ok = await confirm({
      title: '禁用 Key',
      message: `禁用后该 key 立即失效，拓展需要重新配置。确定禁用 ${k.key_prefix}？`,
      okLabel: '禁用',
    });
    if (!ok) return;
    try {
      await app.client.request('PATCH', `/keys/${encodeURIComponent(k.id)}`, { status: 'disabled' });
      toast('已禁用', 'ok');
      await load();
    } catch (err) {
      toast(errorText(err), 'error');
    }
  }

  async function remove(k: KeyRow) {
    const ok = await confirm({
      title: '删除 Key（物理删除）',
      message: '删除不可恢复：该 key 立即失效且无法再查看。只想临时停用请用「禁用」。',
      okLabel: '删除',
    });
    if (!ok) return;
    try {
      await app.client.request('DELETE', `/keys/${encodeURIComponent(k.id)}`);
      toast('已删除', 'ok');
      await load();
    } catch (err) {
      toast(errorText(err), 'error');
    }
  }

  return (
    <>
      <PageHead title="应用 Key" sub="完整 key 只在创建时展示一次；此后只显示前缀" />
      <ErrorBanner error={error} />
      <Card title="Key 列表" flush actions={<button className="primary small" onClick={() => setCreating(true)}>创建 Key</button>}>
        {keys === null ? (
          <div className="card-body faint small">加载中…</div>
        ) : keys.length === 0 ? (
          <Empty>还没有 Key。创建后把它填进浏览器拓展的配置区。</Empty>
        ) : (
          <table>
            <thead>
              <tr>
                <th>前缀</th>
                <th>备注</th>
                <th>状态</th>
                <th>创建时间</th>
                <th>最近使用</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {keys.map((k) => (
                <tr key={k.id}>
                  <td className="mono">{k.key_prefix}</td>
                  <td>{k.note || <span className="faint">—</span>}</td>
                  <td>
                    <Badge tone={k.status === 'active' ? 'ok' : ''}>{k.status === 'active' ? '启用' : '已禁用'}</Badge>
                  </td>
                  <td className="small">{fmtTime(k.created_at)}</td>
                  <td className="small">{k.last_used_at ? relTime(k.last_used_at) : <span className="faint">从未</span>}</td>
                  <td>
                    <div className="row tight">
                      {k.status === 'active' && (
                        <button className="small" onClick={() => disable(k)}>
                          禁用
                        </button>
                      )}
                      <button className="small danger" onClick={() => remove(k)}>
                        删除
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      <Card title="Key 的能力边界（05 §1.3）">
        <p className="small muted">可以提交核查、拉取条目、提交反馈、上传 xlsx、拉取导出数据；不能充值、改密或创建子 key。</p>
        <p className="small muted">作业人员与普通用户使用同一套 key（B1：不隔离 To C 与作业）。</p>
      </Card>

      {creating && (
        <Modal title="创建 Key" onClose={() => setCreating(false)}>
          <div className="dlg-body">
            <label className="field">
              <span>备注（可选）</span>
              <input type="text" value={note} onChange={(e) => setNote(e.target.value)} placeholder="如：工作机" />
            </label>
          </div>
          <div className="dlg-foot">
            <button onClick={() => setCreating(false)}>取消</button>
            <button className="primary" onClick={create}>
              创建
            </button>
          </div>
        </Modal>
      )}

      {created && (
        <Modal title="Key 已创建 — 只显示这一次" onClose={() => setCreated(null)}>
          <div className="dlg-body">
            <div className="banner warn">关闭本窗口后将无法再次查看完整 key。请立即复制并妥善保存。</div>
            <pre style={{ background: 'var(--surface-2)', padding: 10, borderRadius: 'var(--radius-sm)', overflowX: 'auto', wordBreak: 'break-all', whiteSpace: 'pre-wrap' }}>
              {created.key}
            </pre>
            <p className="small faint">
              前缀：{created.key_prefix} · 备注：{created.note || '—'}
            </p>
          </div>
          <div className="dlg-foot">
            <button
              className="primary"
              onClick={() => {
                void navigator.clipboard?.writeText(created.key);
                toast('已复制到剪贴板', 'ok');
              }}
            >
              复制完整 key
            </button>
            <button onClick={() => setCreated(null)}>我已保存</button>
          </div>
        </Modal>
      )}
      {dialog}
    </>
  );
}

/** 05 §1.5 low-balance banner; server computes the level, the UI only displays it. */
export function QuotaNote() {
  const { balance } = useApp();
  if (!balance || balance.low_level === 'none') return null;
  const critical = balance.low_level === 'critical';
  return (
    <div className={`banner ${critical ? 'danger' : 'warn'}`}>
      <strong>{critical ? '额度严重不足' : '额度偏低'}</strong>
      <span>
        当前余额 {balance.balance}，预计可完成 {balance.estimated_remaining_items} 条。
      </span>
      <span className="spacer" />
      <a href="#/credits">去充值</a>
    </div>
  );
}

void StateBadge;
void navigate;
