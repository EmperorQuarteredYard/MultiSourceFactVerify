/** Users: search, credit grant, role change (05 §2.4 / D-5 / D-12 / D-13). */
import { useEffect, useState } from 'react';
import { useAdmin, adminErrorText } from '../context';
import { AdoptionBadge, Badge, Card, Empty, ErrorBanner, Modal, PageHead, Stat, fmtTime, useConfirmDialog } from '../../../shared/ui/kit';
import { navigate } from '../router';

interface AdminUser {
  user_id: string;
  email: string;
  authority: string;
  role: string;
  status: string;
  credit_balance: number;
  registered_via: string;
  created_at: string;
  detail?: { internal_id?: number };
}

export function UsersPage({ initialQuery }: { initialQuery: string }) {
  const { app, toast } = useAdmin();
  const [q, setQ] = useState(initialQuery);
  const [query, setQuery] = useState(initialQuery);
  const [users, setUsers] = useState<AdminUser[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [grantTarget, setGrantTarget] = useState<AdminUser | null>(null);
  const [amount, setAmount] = useState('30');
  const [reason, setReason] = useState('');
  const { confirm, dialog } = useConfirmDialog();

  async function load() {
    try {
      const data = await app.client.request<{ users: AdminUser[] }>(
        'GET',
        `/admin/v1/users${query.trim() ? `?q=${encodeURIComponent(query.trim())}` : ''}`,
      );
      setUsers(data.users);
      setError(null);
    } catch (err) {
      setError(err);
    }
  }

  useEffect(() => {
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [app, query]);

  async function grant() {
    if (!grantTarget) return;
    try {
      const res = await app.client.request<{ credit_balance: number }>('POST', '/admin/v1/credits/grant', {
        user_id: grantTarget.user_id,
        delta: Number(amount),
        reason,
      });
      toast(`${grantTarget.email} 余额 → ${res.credit_balance}`, 'ok');
      setGrantTarget(null);
      setReason('');
      await load();
    } catch (err) {
      toast(adminErrorText(err), 'error');
    }
  }

  async function toggleRole(u: AdminUser) {
    const next = u.role === 'admin' ? 'user' : 'admin';
    const ok = await confirm({
      title: next === 'admin' ? '升为管理员' : '降为普通用户',
      message:
        next === 'admin'
          ? '该账号将可以访问 /admin/v1/*，包括用户与计费数据。请确认。'
          : '该账号将立即失去管理端访问权限。请确认。',
      okLabel: '确认',
      danger: next !== 'admin',
    });
    if (!ok) return;
    try {
      await app.client.request('PATCH', `/admin/v1/users/${encodeURIComponent(u.user_id)}/role`, { role: next });
      toast('角色已更新并记审计', 'ok');
      await load();
    } catch (err) {
      toast(adminErrorText(err), 'error');
    }
  }

  return (
    <>
      <PageHead title="用户" sub="余额、等级、角色与注册方式" />
      <ErrorBanner error={error} />
      <Card>
        <div className="row">
          <input type="text" value={q} onChange={(e) => setQ(e.target.value)} placeholder="邮箱或 user_id" />
          <button className="primary" onClick={() => setQuery(q)}>
            搜索
          </button>
        </div>
        <p className="small faint" style={{ marginTop: 8 }}>
          列表、赠送积分与改角色均已由服务端提供（D-5 / D-12 / D-13），本页演示版用页面内 mock 应答。
        </p>
      </Card>
      <Card flush>
        {!users ? (
          <div className="card-body faint small">加载中…</div>
        ) : users.length === 0 ? (
          <Empty>没有匹配的用户</Empty>
        ) : (
          <table>
            <thead>
              <tr>
                <th>邮箱</th>
                <th>user_id</th>
                <th>等级</th>
                <th>角色</th>
                <th>余额</th>
                <th>注册方式</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {users.map((u) => (
                <tr key={u.user_id}>
                  <td>{u.email}</td>
                  <td className="mono small">{u.user_id}</td>
                  <td>{u.authority === 'cobuilder' ? <Badge tone="info">共建者</Badge> : <Badge>基础</Badge>}</td>
                  <td>{u.role === 'admin' ? <Badge tone="danger">管理员</Badge> : <Badge>用户</Badge>}</td>
                  <td className="num">{u.credit_balance}</td>
                  <td>{u.registered_via === 'invite' ? '邀请码' : '公开注册'}</td>
                  <td>
                    <div className="row tight">
                      <button className="small" onClick={() => navigate(`#/users/${u.user_id}`)}>
                        详情
                      </button>
                      <button className="small" onClick={() => setGrantTarget(u)}>
                        赠送积分
                      </button>
                      <button className="small" onClick={() => toggleRole(u)}>
                        {u.role === 'admin' ? '降为普通' : '升为管理员'}
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>

      {grantTarget && (
        <Modal title={`赠送积分 — ${grantTarget.email}`} onClose={() => setGrantTarget(null)}>
          <div className="dlg-body">
            <div className="banner warn">赠送会写审计，单次与单日有上限（05 §2.4）。</div>
            <label className="field">
              <span>数量</span>
              <input type="number" min={1} value={amount} onChange={(e) => setAmount(e.target.value)} />
            </label>
            <label className="field">
              <span>原因</span>
              <input type="text" value={reason} onChange={(e) => setReason(e.target.value)} placeholder="如：内测赠送" />
            </label>
          </div>
          <div className="dlg-foot">
            <button onClick={() => setGrantTarget(null)}>取消</button>
            <button className="primary" onClick={grant}>
              确认赠送
            </button>
          </div>
        </Modal>
      )}
      {dialog}
    </>
  );
}

interface AdminItemRow {
  item_id: string;
  fact_id: string;
  claim_text: string;
  status: string;
  adoption_status: string;
}

export function UserDetailPage({ userId }: { userId: string }) {
  const { app } = useAdmin();
  const [user, setUser] = useState<AdminUser | null>(null);
  const [items, setItems] = useState<AdminItemRow[]>([]);
  const [error, setError] = useState<unknown>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        // 05 §2.4: the detail page lists this user's items only. Without
        // `user_id` every item on the platform would land here.
        const [u, list] = await Promise.all([
          app.client.request<AdminUser>('GET', `/admin/v1/users/${encodeURIComponent(userId)}`),
          app.client.request<{ items: AdminItemRow[] }>(
            'GET',
            `/admin/v1/items?user_id=${encodeURIComponent(userId)}&limit=50`,
          ),
        ]);
        if (cancelled) return;
        setUser(u);
        setItems(list.items);
      } catch (err) {
        if (!cancelled) setError(err);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [app, userId]);

  if (!user) {
    return (
      <>
        <PageHead title="用户" sub={userId} />
        <ErrorBanner error={error} />
        {!error && <Card>加载中…</Card>}
      </>
    );
  }

  return (
    <>
      <PageHead title={user.email} sub={`user_id ${user.user_id}`} />
      <ErrorBanner error={error} />
      <div className="row" style={{ marginBottom: 10 }}>
        <button className="small" onClick={() => navigate('#/users')}>
          返回列表
        </button>
      </div>
      <div className="grid cols-4" style={{ marginBottom: 14 }}>
        <Stat label="余额" value={user.credit_balance} />
        <Stat label="等级" value={user.authority === 'cobuilder' ? '共建者' : '基础'} />
        <Stat label="角色" value={user.role} />
        <Stat label="状态" value={user.status} />
      </div>
      <Card title="基本信息">
        <table>
          <tbody>
            <tr>
              <th>注册方式</th>
              <td>{user.registered_via === 'invite' ? '邀请码' : '公开注册'}</td>
            </tr>
            <tr>
              <th>注册时间</th>
              <td>{fmtTime(user.created_at)}</td>
            </tr>
            <tr>
              <th>内部 ID</th>
              <td className="mono">{user.detail?.internal_id ?? '—'}</td>
            </tr>
          </tbody>
        </table>
      </Card>
      <Card title="最近条目" flush>
        <table>
          <thead>
            <tr>
              <th>Fact ID</th>
              <th>陈述</th>
              <th>状态</th>
              <th>采纳</th>
            </tr>
          </thead>
          <tbody>
            {items.slice(0, 8).map((it) => (
              <tr key={it.item_id} style={{ cursor: 'pointer' }} onClick={() => navigate(`#/items/${it.item_id}`)}>
                <td className="mono">{it.fact_id}</td>
                <td>
                  <div style={{ maxWidth: 360 }}>{it.claim_text || '—'}</div>
                </td>
                <td>
                  <Badge>{it.status}</Badge>
                </td>
                <td>
                  <AdoptionBadge value={it.adoption_status} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
    </>
  );
}
