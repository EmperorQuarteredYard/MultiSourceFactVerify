import { useState } from 'react';
import { useAction, useApiQuery, useApp } from '../../shared/ui/context';
import { Badge, Card, ConfirmButton, DataTable, ErrorNote, Loading } from '../../shared/ui/components';
import { formatDateTime, formatPercent } from '../../shared/ui/format';
import { useRoute, useSetQuery } from '../../shared/ui/router';
import type { ApiData } from '../../shared/types/contracts';

type RuleRow = ApiData['GET /admin/v1/domain-rules']['items'][number];
const KINDS = ['', 'black', 'white', 'observe'];

export function RulesPage() {
  const app = useApp();
  const route = useRoute();
  const setQuery = useSetQuery();
  const kind = route.query.get('kind') ?? '';
  const rules = useApiQuery(() => app.api.admin.domainRules({ kind: kind || undefined }), [kind]);
  const patch = useAction();
  const [draft, setDraft] = useState<Record<number, { kind: string; reason: string }>>({});

  const setRow = (id: number, key: 'kind' | 'reason', value: string) =>
    setDraft((prev) => ({ ...prev, [id]: { kind: key === 'kind' ? value : prev[id]?.kind ?? '', reason: key === 'reason' ? value : prev[id]?.reason ?? '' } }));

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>域名规则</h1>
          <p className="page-sub">
            黑名单在解析阶段丢弃证据链接（fetch 仍可读取）；白名单直接标为权威；观察只累计统计，不参与丢弃或覆盖。
          </p>
        </div>
        <select value={kind} onChange={(e) => setQuery({ kind: e.target.value })} style={{ width: 140 }}>
          {KINDS.map((k) => (
            <option key={k || 'all'} value={k}>
              {k || '全部类型'}
            </option>
          ))}
        </select>
      </div>

      <Card title="规则列表">
        {rules.loading && <Loading />}
        {rules.error && <ErrorNote>{rules.error}</ErrorNote>}
        {patch.error && <ErrorNote>{patch.error}</ErrorNote>}
        {rules.data && (
          <DataTable<RuleRow>
            rows={rules.data.items}
            getKey={(row) => String(row.id)}
            empty="没有域名规则。"
            columns={[
              { key: 'domain', title: '域名', render: (row) => <span className="mono">{row.domain}</span> },
              { key: 'kind', title: '类型', render: (row) => <Badge tone={row.kind === 'black' ? 'bad' : row.kind === 'white' ? 'good' : 'neutral'}>{row.kind}</Badge> },
              { key: 'samples', title: '样本', numeric: true, render: (row) => row.sample_count },
              { key: 'ratio', title: '无关比例', numeric: true, render: (row) => formatPercent(row.unrelated_ratio) },
              { key: 'source', title: '来源', render: (row) => row.source },
              { key: 'status', title: '状态', render: (row) => row.status },
              { key: 'updated', title: '更新时间', render: (row) => <span className="nowrap">{formatDateTime(row.updated_at)}</span> },
              {
                key: 'action',
                title: '改为',
                render: (row) => (
                  <div className="inline-actions">
                    <select
                      value={draft[row.id]?.kind ?? ''}
                      onChange={(e) => setRow(row.id, 'kind', e.target.value)}
                      style={{ width: 100 }}
                      aria-label={`${row.domain} 规则类型`}
                    >
                      <option value="">选择</option>
                      <option value="black">black</option>
                      <option value="white">white</option>
                      <option value="observe">observe</option>
                    </select>
                    <input
                      type="text"
                      placeholder="理由"
                      value={draft[row.id]?.reason ?? ''}
                      onChange={(e) => setRow(row.id, 'reason', e.target.value)}
                      style={{ width: 130 }}
                      aria-label={`${row.domain} 变更理由`}
                    />
                    <ConfirmButton
                      confirmLabel="确认变更"
                      disabled={patch.pending || !draft[row.id]?.kind || !draft[row.id]?.reason.trim()}
                      onConfirm={async () => {
                        await patch.run(async () => {
                          await app.api.admin.patchDomainRule(row.id, {
                            kind: draft[row.id].kind as 'black' | 'white' | 'observe',
                            reason: draft[row.id].reason,
                          });
                          setDraft((prev) => ({ ...prev, [row.id]: { kind: '', reason: '' } }));
                          rules.reload();
                        });
                      }}
                    >
                      保存
                    </ConfirmButton>
                  </div>
                ),
              },
            ]}
          />
        )}
        <p className="field-hint">列表接口当前不支持按无关比例与样本数排序，也不返回 total 字段；所有变更写审计。</p>
      </Card>
    </div>
  );
}
