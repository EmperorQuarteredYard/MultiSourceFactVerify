/** Contract coverage: every enum, threshold and message the demo shows. */
import { CONTRACTS } from '../../../shared/types/contracts';
import { Card, PageHead } from '../../../shared/ui/kit';

export function DebugPage() {
  const ids = Object.keys(CONTRACTS).sort();
  return (
    <>
      <PageHead title="契约覆盖" sub="静态页的枚举、阈值与文案都来自这批样本" />
      <Card>
        <p className="small muted">
          生成方式：<code>npm run gen</code>。样本目录 <code>server/testdata/contracts</code> 是唯一来源，禁止手改生成物。
        </p>
        <p className="small muted">共 {ids.length} 个样本。</p>
      </Card>
      <Card flush>
        <table>
          <thead>
            <tr>
              <th>id</th>
              <th>doc</th>
              <th>用途</th>
            </tr>
          </thead>
          <tbody>
            {ids.map((id) => {
              const c = (CONTRACTS as Record<string, { doc?: string; notes?: string }>)[id];
              return (
                <tr key={id}>
                  <td className="mono small">{id}</td>
                  <td className="small">{c.doc || '—'}</td>
                  <td className="small muted">{c.notes || ''}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </Card>
    </>
  );
}
