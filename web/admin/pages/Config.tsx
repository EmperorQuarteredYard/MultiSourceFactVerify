import { useEffect, useState } from 'react';
import { useAction, useApiQuery, useApp } from '../../shared/ui/context';
import { Card, DefinitionList, ErrorNote, Field, Loading } from '../../shared/ui/components';

const BOUNDS = {
  max_search_per_task: [1, 10],
  max_fetch_per_task: [1, 20],
  fetch_text_max_chars: [2000, 20000],
  max_tokens_per_task: [8192, 131072],
} as const;

type BudgetKey = keyof typeof BOUNDS;
const FIELDS: Array<{ key: BudgetKey; label: string; hint: string }> = [
  { key: 'max_search_per_task', label: '每条任务最多检索', hint: '1–10' },
  { key: 'max_fetch_per_task', label: '每条任务最多抓取', hint: '1–20' },
  { key: 'fetch_text_max_chars', label: '单页正文截断', hint: '2000–20000 字符' },
  { key: 'max_tokens_per_task', label: '每条任务 token 上限', hint: '8192–131072' },
];

export function ConfigPage() {
  const app = useApp();
  const budget = useApiQuery(() => app.api.admin.taskBudget(), []);
  const cache = useApiQuery(() => app.api.admin.fetchCache(), []);
  const save = useAction();
  const purge = useAction();
  const [values, setValues] = useState<Record<BudgetKey, number>>({
    max_search_per_task: 3,
    max_fetch_per_task: 12,
    fetch_text_max_chars: 8000,
    max_tokens_per_task: 32768,
  });
  const [reason, setReason] = useState('');
  const [hash, setHash] = useState('');

  useEffect(() => {
    if (budget.data) {
      setValues({
        max_search_per_task: budget.data.max_search_per_task,
        max_fetch_per_task: budget.data.max_fetch_per_task,
        fetch_text_max_chars: budget.data.fetch_text_max_chars,
        max_tokens_per_task: budget.data.max_tokens_per_task,
      });
    }
  }, [budget.data]);

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>预算与缓存</h1>
          <p className="page-sub">单任务资源预算直接影响毛利；变更需理由并写审计。缓存只提供 L1 条目数与按 url_hash 清理。</p>
        </div>
      </div>

      <div className="split">
        <Card title="单任务资源预算">
          {budget.loading && <Loading />}
          {budget.error && <ErrorNote>{budget.error}</ErrorNote>}
          {budget.data && (
            <>
              <DefinitionList
                items={[
                  { term: '档位', value: budget.data.rigor },
                  { term: '当前检索上限', value: budget.data.max_search_per_task },
                  { term: '当前抓取上限', value: budget.data.max_fetch_per_task },
                  { term: '当前正文截断', value: `${budget.data.fetch_text_max_chars} 字符` },
                  { term: '当前 token 上限', value: budget.data.max_tokens_per_task },
                ]}
              />
              <div className="sep" />
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  save.run(async () => {
                    await app.api.admin.patchTaskBudget({ ...values, rigor: 'full', reason: reason.trim() });
                    setReason('');
                    budget.reload();
                  });
                }}
              >
                <div className="form-row">
                  {FIELDS.map((f) => (
                    <Field key={f.key} label={f.label} hint={f.hint}>
                      <input
                        type="number"
                        min={BOUNDS[f.key][0]}
                        max={BOUNDS[f.key][1]}
                        value={values[f.key]}
                        onChange={(e) => setValues((prev) => ({ ...prev, [f.key]: Number(e.target.value) }))}
                      />
                    </Field>
                  ))}
                </div>
                <Field label="变更理由" hint="必填，写审计">
                  <input type="text" value={reason} onChange={(e) => setReason(e.target.value)} required />
                </Field>
                {save.error && <ErrorNote>{save.error}</ErrorNote>}
                <button type="submit" className="btn" disabled={save.pending || !reason.trim()}>
                  保存预算
                </button>
              </form>
              <p className="field-hint">默认值遵循 B10（检索 3 / 抓取 12 / 截断 8000 / token 32768）。</p>
            </>
          )}
        </Card>

        <Card title="L1 缓存">
          {cache.loading && <Loading />}
          {cache.error && <ErrorNote>{cache.error}</ErrorNote>}
          {cache.data && (
            <DefinitionList
              items={[
                { term: 'fetch 条目', value: cache.data.fetch.entries },
                { term: 'search 条目', value: cache.data.search.entries },
              ]}
            />
          )}
          <div className="sep" />
          <Field label="按 url_hash 清理" hint="写审计；当前实现未提供按域名批量清理与 TTL 分桶">
            <input type="text" value={hash} onChange={(e) => setHash(e.target.value)} placeholder="9f3c…" />
          </Field>
          <button
            type="button"
            className="btn btn-danger-ghost"
            disabled={!hash.trim() || purge.pending}
            onClick={() =>
              purge.run(async () => {
                await app.api.admin.deleteFetchCache(hash.trim());
                setHash('');
                cache.reload();
              })
            }
          >
            删除这条缓存
          </button>
          {purge.error && <ErrorNote>{purge.error}</ErrorNote>}
        </Card>
      </div>
    </div>
  );
}
