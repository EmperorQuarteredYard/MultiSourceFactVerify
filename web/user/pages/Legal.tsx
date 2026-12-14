import { Card } from '../../shared/ui/components';

export type LegalKind = 'privacy' | 'terms';

const TITLES: Record<LegalKind, string> = { privacy: '隐私政策', terms: '用户协议' };

export function LegalPage({ kind }: { kind: LegalKind }) {
  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>{TITLES[kind]}</h1>
          <p className="page-sub">内测版 · 最近更新 2026-12-14</p>
        </div>
      </div>
      <Card>
        <div className="prose">
          {kind === 'privacy' ? <Privacy /> : <Terms />}
        </div>
      </Card>
    </div>
  );
}

function Privacy() {
  return (
    <>
      <h3>我们处理哪些数据</h3>
      <ul>
        <li>账号：邮箱、密码哈希、注册方式与等级；不保存密码明文。</li>
        <li>业务：你提交的待查证陈述、批次与标注任务标识、核验结果与证据链接。</li>
        <li>运行：请求日志、IP 哈希、API Key 前缀与最近使用时间；不保存 IP 明文。</li>
      </ul>
      <h3>用途</h3>
      <p>用于账号鉴权、事实核验、结果回填、计费与故障排查；不会出售或用于广告投放。</p>
      <h3>第三方</h3>
      <p>
        核验会调用大模型与搜索 / 抓取服务，待查证陈述与检索式会发送给这些上游；上游按各自条款处理数据。
        除完成核验所必需外，不向第三方共享账号信息。
      </p>
      <h3>保留与删除</h3>
      <p>
        业务数据保留至你删除或账号注销。注销后账号立即不可登录，<strong>30 天</strong>后物理清理业务数据；
        已结算的积分流水与审计记录按对账需要保留。
      </p>
      <h3>你的权利</h3>
      <p>你可以在设置页导出数据、在账号页注销，或联系维护者请求更正与删除。</p>
    </>
  );
}

function Terms() {
  return (
    <>
      <h3>服务性质</h3>
      <p>
        本系统是<strong>辅助工具</strong>：结论由模型与检索辅助生成，可能存在错误，不替代人工复核，
        也不构成法律、医疗、投资等专业意见。最终以来源原文为准。
      </p>
      <h3>账号与凭据</h3>
      <p>你应妥善保管账号、API Key 与拓展本地数据；Key 泄露或设备丢失请立即禁用。</p>
      <h3>使用限制</h3>
      <p>
        不得提交违法内容、侵犯他人权益的内容，不得对服务进行攻击、探测或绕过限流；
        自动化使用第三方平台时，应自行确认该平台条款并承担相应风险。
      </p>
      <h3>计费与变更</h3>
      <p>内测期不开放充值，积分由管理员赠送；计费口径以使用手册为准。功能与条款可能随内测调整。</p>
      <h3>责任边界</h3>
      <p>在法律允许范围内，因依赖本工具结论造成的损失由使用者自行承担；我们会尽力保障服务可用与数据安全。</p>
    </>
  );
}
