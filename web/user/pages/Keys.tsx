import { useState } from 'react';
import { useAction, useApiQuery, useApp } from '../../shared/ui/context';
import { Badge, Card, ConfirmButton, CopyButton, DataTable, ErrorNote, Field, Loading, Pager } from '../../shared/ui/components';
import { formatDateTime } from '../../shared/ui/format';
import { useRoute, useSetQuery } from '../../shared/ui/router';
import type { ApiData } from '../../shared/types/contracts';

type KeyView = ApiData['GET /api/v1/keys']['items'][number];
type KeyCreated = ApiData['POST /api/v1/keys'];

export function KeysPage() {
  const app = useApp();
  const route = useRoute();
  const setQuery = useSetQuery();
  const cursor = route.query.get('cursor') ?? undefined;
  const [note, setNote] = useState('');
  const [created, setCreated] = useState<KeyCreated | null>(null);
  const create = useAction();
  const list = useApiQuery(() => app.api.keys.list({ cursor }), [cursor]);
  const disable = useAction();
  const remove = useAction();

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>API Key</h1>
          <p className="page-sub">
            所有 Key 权限相同，可用于拓展端、REST 与 MCP 客户端。完整 Key 只在创建时展示一次；禁用可逆，删除不可逆。
          </p>
        </div>
      </div>

      <Card title="创建 Key">
        <form
          className="form-row"
          style={{ alignItems: 'end' }}
          onSubmit={(e) => {
            e.preventDefault();
            create.run(async () => {
              const out = await app.api.keys.create(note.trim());
              setCreated(out);
              setNote('');
              list.reload();
            });
          }}
        >
          <Field label="备注" hint="例如：办公室 Chrome / 数据脚本">
            <input type="text" value={note} onChange={(e) => setNote(e.target.value)} placeholder="这把 Key 用在哪里" />
          </Field>
          <div className="field">
            <button className="btn" type="submit" disabled={create.pending}>
              {create.pending ? '创建中…' : '创建 Key'}
            </button>
          </div>
        </form>
        {create.error && <ErrorNote>{create.error}</ErrorNote>}
        {created && (
          <div className="banner banner-warn" style={{ marginTop: 12 }}>
            <div>
              <strong>请立即保存：</strong>
              <code style={{ wordBreak: 'break-all' }}>{created.key}</code>
              <div className="field-hint">关闭后无法再次查看完整 Key，只能禁用或删除后重建。</div>
            </div>
            <div className="banner-action">
              <CopyButton text={created.key} label="复制 Key" />
            </div>
          </div>
        )}
      </Card>

      <Card title="Key 列表">
        {list.loading && <Loading />}
        {list.error && <ErrorNote>{list.error}</ErrorNote>}
        {disable.error && <ErrorNote>{disable.error}</ErrorNote>}
        {remove.error && <ErrorNote>{remove.error}</ErrorNote>}
        {list.data && (
          <>
            <DataTable<KeyView>
              rows={list.data.items}
              getKey={(row) => row.key_id}
              empty="还没有 Key。创建一把并填入拓展端即可开始作业。"
              columns={[
                { key: 'masked', title: 'Key', render: (row) => <span className="mono">{row.masked}</span> },
                { key: 'note', title: '备注', render: (row) => row.note || <span className="muted">—</span> },
                {
                  key: 'status',
                  title: '状态',
                  render: (row) => <Badge tone={row.status === 'active' ? 'good' : 'muted'}>{row.status === 'active' ? '启用' : '已禁用'}</Badge>,
                },
                { key: 'last', title: '最近使用', render: (row) => <span className="nowrap">{formatDateTime(row.last_used_at)}</span> },
                { key: 'created', title: '创建时间', render: (row) => <span className="nowrap">{formatDateTime(row.created_at)}</span> },
                {
                  key: 'actions',
                  title: '操作',
                  render: (row) => (
                    <div className="inline-actions">
                      {row.status === 'active' && (
                        <ConfirmButton
                          confirmLabel="确认禁用"
                          disabled={disable.pending}
                          onConfirm={async () => {
                            await disable.run(async () => {
                              await app.api.keys.disable(row.key_id);
                              list.reload();
                            });
                          }}
                        >
                          禁用
                        </ConfirmButton>
                      )}
                      <ConfirmButton
                        confirmLabel="确认删除"
                        disabled={remove.pending}
                        onConfirm={async () => {
                          await remove.run(async () => {
                            await app.api.keys.remove(row.key_id);
                            list.reload();
                          });
                        }}
                      >
                        删除
                      </ConfirmButton>
                    </div>
                  ),
                },
              ]}
            />
            <Pager
              hasMore={Boolean(list.data.next_cursor)}
              busy={list.loading}
              onMore={() => setQuery({ cursor: list.data?.next_cursor })}
              onReset={() => setQuery({ cursor: null })}
            />
          </>
        )}
      </Card>

      <Card title="能做什么、不能做什么">
        <ul className="prose-list">
          <li>可以：创建批次与批量入库、提交核查、拉取标注任务、提交反馈、拉取导出数据，以及作为 MCP 客户端凭据。</li>
          <li>不可以：充值、改密、创建子 Key——这些需要登录后用 JWT 完成。</li>
          <li>禁用后立即失效（含缓存），可随时删除；删除只记录前缀，不保留哈希。</li>
        </ul>
      </Card>
    </div>
  );
}
