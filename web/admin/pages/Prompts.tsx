import { useState } from 'react';
import { useAction, useApiQuery, useApp } from '../../shared/ui/context';
import { Badge, Card, ConfirmButton, DataTable, DefinitionList, ErrorNote, Field, Loading } from '../../shared/ui/components';
import { formatDateTime } from '../../shared/ui/format';
import { useRoute, useSetQuery } from '../../shared/ui/router';
import type { ApiData } from '../../shared/types/contracts';

type PromptRow = ApiData['GET /admin/v1/prompt-versions']['items'][number];

const BLOCK_TEMPLATE = {
  role: '',
  workflow: '',
  budget: '',
  'format.full': '',
  'format.norm': '',
  'format.lite': '',
  constraints: '',
  blacklist: [],
  language: '中文',
  authority: '',
};

const STATUSES = ['', 'draft', 'gray', 'active', 'archived'];

export function PromptsPage() {
  const app = useApp();
  const route = useRoute();
  const setQuery = useSetQuery();
  const status = route.query.get('status') ?? '';
  const selectedId = Number(route.query.get('id')) || 0;

  const versions = useApiQuery(() => app.api.admin.promptVersions({ status: status || undefined }), [status]);
  const selected = versions.data?.items.find((v) => v.id === selectedId) ?? null;

  const [blocksJson, setBlocksJson] = useState(JSON.stringify(BLOCK_TEMPLATE, null, 2));
  const [note, setNote] = useState('');
  const [taskText, setTaskText] = useState('公司于 1999 年成立于深圳');
  const [preview, setPreview] = useState<ApiData['POST /admin/v1/prompt-versions/:id/preview'] | null>(null);
  const create = useAction();
  const update = useAction();
  const activate = useAction();
  const rollback = useAction();
  const runPreview = useAction();

  const parseBlocks = (): Record<string, unknown> | null => {
    try {
      const parsed = JSON.parse(blocksJson) as unknown;
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return null;
      return parsed as Record<string, unknown>;
    } catch {
      return null;
    }
  };

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>提示词</h1>
          <p className="page-sub">保存草稿即生成新版本；只能编辑 draft / gray。激活与回滚都写审计。</p>
        </div>
        <div className="inline-actions">
          <select value={status} onChange={(e) => setQuery({ status: e.target.value })} style={{ width: 130 }}>
            {STATUSES.map((s) => (
              <option key={s || 'all'} value={s}>
                {s || '全部状态'}
              </option>
            ))}
          </select>
          <ConfirmButton
            confirmLabel="确认回滚到上一版本"
            disabled={rollback.pending}
            onConfirm={async () => {
              await rollback.run(async () => {
                const target = versions.data?.items.find((v) => v.status === 'archived') ?? null;
                if (!target) return;
                await app.api.admin.rollbackPrompt(target.id);
                versions.reload();
              });
            }}
          >
            回滚
          </ConfirmButton>
        </div>
      </div>

      {(create.error || update.error || activate.error || rollback.error) && (
        <ErrorNote>{create.error ?? update.error ?? activate.error ?? rollback.error}</ErrorNote>
      )}

      <div className="split">
        <div className="stack">
          <Card title="版本列表">
            {versions.loading && <Loading />}
            {versions.error && <ErrorNote>{versions.error}</ErrorNote>}
            {versions.data && (
              <DataTable<PromptRow>
                rows={versions.data.items}
                getKey={(row) => String(row.id)}
                empty="还没有版本。"
                columns={[
                  {
                    key: 'version',
                    title: '版本',
                    render: (row) => (
                      <a href={`#/prompts?id=${row.id}`} className="mono">
                        {row.version}
                      </a>
                    ),
                  },
                  { key: 'status', title: '状态', render: (row) => <Badge tone={row.status === 'active' ? 'good' : row.status === 'draft' ? 'neutral' : 'muted'}>{row.status}</Badge> },
                  { key: 'gray', title: '灰度', numeric: true, render: (row) => `${Math.round(row.gray_ratio * 100)}%` },
                  { key: 'note', title: '备注', render: (row) => row.note || '—' },
                  { key: 'created', title: '创建', render: (row) => <span className="nowrap">{formatDateTime(row.created_at)}</span> },
                ]}
              />
            )}
            <p className="field-hint">列表接口不返回 blocks；编辑时请粘贴完整区块 JSON（10 个键）。</p>
          </Card>

          <Card title={selected ? `编辑 ${selected.version}` : '新建版本'}>
            {selected && (
              <DefinitionList
                items={[
                  { term: '版本', value: <span className="mono">{selected.version}</span> },
                  { term: '状态', value: selected.status },
                  { term: '备注', value: selected.note || '—' },
                ]}
              />
            )}
            <Field label="blocks（JSON）" hint="10 个区块：role / workflow / budget / format.full / format.norm / format.lite / constraints / blacklist / language / authority">
              <textarea value={blocksJson} onChange={(e) => setBlocksJson(e.target.value)} style={{ minHeight: 220 }} />
            </Field>
            <Field label="备注">
              <input type="text" value={note} onChange={(e) => setNote(e.target.value)} placeholder={selected?.note || '这次改了什么'} />
            </Field>
            <div className="inline-actions">
              <button
                type="button"
                className="btn"
                disabled={create.pending || update.pending}
                onClick={() => {
                  const blocks = parseBlocks();
                  if (!blocks) {
                    create.run(async () => Promise.reject(new Error('blocks 必须是合法 JSON 对象')));
                    return;
                  }
                  if (selected) {
                    update.run(async () => {
                      await app.api.admin.updatePrompt(selected.id, { blocks, note: note || undefined });
                      versions.reload();
                    });
                  } else {
                    create.run(async () => {
                      const out = await app.api.admin.createPrompt({ blocks, note: note || '' });
                      setQuery({ id: out.id });
                      versions.reload();
                    });
                  }
                }}
              >
                {selected ? '保存草稿' : '新建草稿'}
              </button>
              {selected && selected.status !== 'active' && (
                <ConfirmButton
                  confirmLabel="确认激活（旧 active 转 archived）"
                  disabled={activate.pending}
                  onConfirm={async () => {
                    await activate.run(async () => {
                      await app.api.admin.activatePrompt(selected.id);
                      versions.reload();
                    });
                  }}
                >
                  激活
                </ConfirmButton>
              )}
            </div>
          </Card>
        </div>

        <div className="stack">
          <Card title="预览">
            <p className="muted" style={{ marginTop: 0 }}>
              预览只返回装配摘要与解析结果，不返回提示词正文；当前实现未调用模型。
            </p>
            <Field label="示例陈述">
              <input type="text" value={taskText} onChange={(e) => setTaskText(e.target.value)} />
            </Field>
            <button
              type="button"
              className="btn"
              disabled={!selected || runPreview.pending || !taskText.trim()}
              onClick={() =>
                runPreview.run(async () => {
                  const out = await app.api.admin.previewPrompt(selected!.id, { task_text: taskText, rigor: 'full' });
                  setPreview(out);
                })
              }
            >
              生成预览
            </button>
            {runPreview.error && <ErrorNote>{runPreview.error}</ErrorNote>}
            {preview && (
              <div style={{ marginTop: 12 }}>
                <DefinitionList
                  items={[
                    { term: '装配摘要', value: <span className="mono" style={{ wordBreak: 'break-all' }}>{preview.assembled_prompt_digest}</span> },
                    { term: '解析', value: preview.parse_ok ? <Badge tone="good">通过</Badge> : <Badge tone="warn">未通过</Badge> },
                    { term: '解析错误', value: preview.parse_errors.length ? preview.parse_errors.join('；') : '—' },
                  ]}
                />
              </div>
            )}
          </Card>

          <Card title="灰度与版本状态机">
            <pre className="mono" style={{ whiteSpace: 'pre-wrap', margin: 0, fontSize: 12 }}>
{`draft ──(放量)──▶ gray ──(全量)──▶ active ──(新版本激活)──▶ archived
  │                 │
  └──(回滚)─────────┴──▶ active（上一版本）`}
            </pre>
            <p className="field-hint">当前实现不支持按比例灰度放量，只接受 gray_ratio 字段写入。</p>
          </Card>
        </div>
      </div>
    </div>
  );
}
