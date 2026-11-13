/** Admin routes: the gap list and boundary notes (kept from the JS version). */
import { Badge, Card, PageHead } from '../../../shared/ui/kit';

const GAPS: Array<[string, string, string, string]> = [
  ['D-1', 'PATCH /me/preferences', '用户站低额度预警设置', '已实现（2026-11-06）'],
  ['D-2', 'GET /me 增加 role', '管理端登录后判定管理员', '已实现（2026-11-06）'],
  ['D-3', 'DELETE /keys/{id} 物理删除', 'PATCH 禁用 / DELETE 删除（Q12）', '已实现（2026-11-06）'],
  ['D-4', 'GET /credits/ledger?from=&to=', '消费明细时间筛选', '已实现（2026-11-06）'],
  ['D-5', 'GET /admin/v1/users', '用户列表与筛选', '已实现（2026-11-06）'],
  ['D-6', 'GET /admin/v1/items', '条目列表与筛选', '已实现（2026-11-06）'],
  ['D-7', 'GET /admin/v1/audit', '审计检索', '已实现（2026-11-06）'],
  ['D-8', 'GET /admin/v1/billing', '计费概览', '已实现（2026-11-06）'],
  ['D-9', 'GET /admin/v1/providers', '模型与成本聚合', '已实现（2026-11-06）'],
  ['D-9b', 'GET /admin/v1/tool-usage · tool-calls', '工具用量与成本拆分', '已实现（2026-10-24）'],
  ['D-10', 'GET /admin/v1/quota', '额度水位', '已实现（2026-11-06）'],
  ['D-11', 'GET /admin/v1/prompts', '提示词只读', '已实现（2026-11-06）'],
  ['D-12', 'POST /admin/v1/credits/grant', '赠送积分', '已实现（2026-11-06）'],
  ['D-13', 'PATCH /admin/v1/users/{id}/role', '修改角色（取代 CLI）', '已实现（2026-11-06）'],
];

export function GapsPage() {
  return (
    <>
      <PageHead title="接口清单" sub="服务端接口与边界说明" />
      <Card flush>
        <table>
          <thead>
            <tr>
              <th>#</th>
              <th>接口</th>
              <th>用途</th>
              <th>状态</th>
            </tr>
          </thead>
          <tbody>
            {GAPS.map((g) => (
              <tr key={g[0]}>
                <td className="mono">{g[0]}</td>
                <td className="mono small">{g[1]}</td>
                <td>{g[2]}</td>
                <td>
                  <Badge tone={g[3].startsWith('已实现') ? 'ok' : g[3] === '未实现' ? 'warn' : ''}>{g[3]}</Badge>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
      <Card title="边界说明">
        <ul className="small muted">
          <li>管理端可以显示 argument / provider / prompt_version / detail；用户端一律不出现（B5、06 §5）。</li>
          <li>管理端不显示提示词正文：契约规定任何前端都不含提示词，管理预览需服务端专门返回。</li>
          <li>写操作（赠送、改角色）需要二次确认并写审计。</li>
        </ul>
      </Card>
    </>
  );
}
