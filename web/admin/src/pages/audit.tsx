/** Audit log (05 §2.1) and the read-only prompt preview (07, 05 §2.6). */
import { useEffect, useState } from 'react';
import { useAdmin } from '../context';
import { Badge, Card, Empty, ErrorBanner, PageHead, RIGOR_LABEL, fmtNum, fmtTime } from '../../../shared/ui/kit';

interface AuditRow {
  id: number;
  actor_type: string;
  actor_id: string;
  action: string;
  target: string;
  detail_json: string;
  created_at: string;
}

export function AuditPage() {
  const { app } = useAdmin();
  const [action, setAction] = useState('');
  const [actor, setActor] = useState('');
  const [entries, setEntries] = useState<AuditRow[] | null>(null);
  const [actions, setActions] = useState<string[]>([]);
  const [error, setError] = useState<unknown>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      const params: string[] = [];
      if (action) params.push(`action=${encodeURIComponent(action)}`);
      if (actor.trim()) params.push(`actor=${encodeURIComponent(actor.trim())}`);
      try {
        const data = await app.client.request<{ entries: AuditRow[]; actions: string[] }>(
          'GET',
          `/admin/v1/audit${params.length ? `?${params.join('&')}` : ''}`,
        );
        if (cancelled) return;
        setEntries(data.entries);
        // The action dictionary comes from the table's distinct values, so a new
        // action cannot be silently missing from the filter.
        if (Array.isArray(data.actions)) setActions(data.actions);
        setError(null);
      } catch (err) {
        if (!cancelled) setError(err);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [app, action, actor]);

  return (
    <>
      <PageHead title="审计日志" sub="人工编辑、升级、赠送、改角色都应留痕（05 §2.8）" />
      <ErrorBanner error={error} />
      <Card>
        <div className="row">
          <select value={action} onChange={(e) => setAction(e.target.value)} style={{ width: 'auto' }}>
            <option value="">全部动作</option>
            {actions.map((a) => (
              <option key={a} value={a}>
                {a}
              </option>
            ))}
          </select>
          <input type="text" value={actor} onChange={(e) => setActor(e.target.value)} placeholder="操作人 ID" />
        </div>
        <p className="small faint" style={{ marginTop: 8 }}>
          审计检索覆盖人工编辑、升级、赠送、改角色与 key 操作。
        </p>
      </Card>
      <Card flush>
        {!entries ? (
          <div className="card-body faint small">加载中…</div>
        ) : entries.length === 0 ? (
          <Empty>没有匹配的审计记录</Empty>
        ) : (
          <table>
            <thead>
              <tr>
                <th>时间</th>
                <th>操作人</th>
                <th>动作</th>
                <th>目标</th>
                <th>详情</th>
              </tr>
            </thead>
            <tbody>
              {entries.map((a) => (
                <tr key={a.id}>
                  <td className="small nowrap">{fmtTime(a.created_at)}</td>
                  <td>
                    <span className="chip">{a.actor_type}</span> <span className="mono small">{a.actor_id}</span>
                  </td>
                  <td>
                    <Badge tone="info">{a.action}</Badge>
                  </td>
                  <td className="mono small">{a.target}</td>
                  <td className="mono small">
                    <div style={{ maxWidth: 380, wordBreak: 'break-all' }}>{a.detail_json}</div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
    </>
  );
}

interface PromptInfo {
  blocks: Array<{ key: string; title: string; chars: number; version: string }>;
  assemblies: Record<string, string>;
  versions: Array<{ version: string; status: string; created_by: string; created_at: string }>;
}

export function PromptsPage() {
  const { app } = useAdmin();
  const [info, setInfo] = useState<PromptInfo | null>(null);
  const [error, setError] = useState<unknown>(null);

  useEffect(() => {
    let cancelled = false;
    app.client
      .request<PromptInfo>('GET', '/admin/v1/prompts')
      .then((got) => !cancelled && setInfo(got))
      .catch((err) => !cancelled && setError(err));
    return () => {
      cancelled = true;
    };
  }, [app]);

  return (
    <>
      <PageHead title="提示词（只读）" sub="只做预览；编辑 / 灰度 / 回滚不在范围内（05 §2.6）" />
      <ErrorBanner error={error} />
      <div className="banner warn">
        提示词文本本身不在本演示中展示：契约 06 §5 禁止任何前端包含提示词内容，管理端预览属于例外，需按服务端接口实际返回渲染。
      </div>
      {!info ? (
        <Card>加载中…</Card>
      ) : (
        <>
          <Card title="默认区块（8 个）" flush>
            <table>
              <thead>
                <tr>
                  <th>区块</th>
                  <th>标题</th>
                  <th className="num">字符数</th>
                  <th>版本</th>
                </tr>
              </thead>
              <tbody>
                {info.blocks.map((b) => (
                  <tr key={b.key}>
                    <td className="mono">{b.key}</td>
                    <td>{b.title}</td>
                    <td className="num">{fmtNum(b.chars)}</td>
                    <td className="mono small">{b.version}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
          <Card title="拼装顺序预览">
            <p className="small faint">按档位拼装；这里只显示区块顺序，不显示内容。</p>
            <table>
              <thead>
                <tr>
                  <th>档位</th>
                  <th>拼装顺序</th>
                </tr>
              </thead>
              <tbody>
                {['full', 'norm', 'lite'].map((k) => (
                  <tr key={k}>
                    <td>{RIGOR_LABEL[k] || k}</td>
                    <td className="small mono">{info.assemblies[k]}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
          <Card title="版本列表">
            <table>
              <thead>
                <tr>
                  <th>版本</th>
                  <th>状态</th>
                  <th>创建人</th>
                  <th>创建时间</th>
                </tr>
              </thead>
              <tbody>
                {info.versions.map((v) => (
                  <tr key={v.version}>
                    <td className="mono small">{v.version}</td>
                    <td>{v.status === 'active' ? <Badge tone="ok">生效中</Badge> : <Badge>已归档</Badge>}</td>
                    <td>{v.created_by}</td>
                    <td className="small">{fmtTime(v.created_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        </>
      )}
    </>
  );
}
