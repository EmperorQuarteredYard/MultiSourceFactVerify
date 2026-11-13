/** User handbook (05 §1.7): these six statements are commitments to the user. */
import { Card, PageHead } from '../../../shared/ui/kit';

const ITEMS: Array<[string, string]> = [
  [
    '`task_id` / `fact_id` 的用途',
    '它们是您自己的任务与事实点标识，用于对账、每日提交统计（page 模式按 task_id + 日期）与证据组命名。它们不含任何内部信息。',
  ],
  [
    '权威性只是辅助判断',
    '「来源是否权威」由平台结合模型判断与来源白名单给出，仅用于帮您快速定位可能更可靠的来源，不能作为判断结论正确与否的唯一依据。请以来源原文为准。',
  ],
  [
    '查证说明的范围',
    '查证说明概括了核查结论与依据，但不逐条标注「哪条链接支撑哪句话」。如需逐条核对，请打开证据链接查看原文。',
  ],
  [
    '不提供「仅权威来源」过滤',
    '平台不提供「只用权威来源」选项，因为大量可查证事实并不存在官方来源；缺少权威来源时会如实标注。',
  ],
  [
    '积分与重试',
    '按档位计价（严谨 5 / 标准 4 / 简洁 2）。核查失败不计费；重试不计费，但有条目级与每日用户级两层上限。',
  ],
  [
    '数据与隐私',
    '仅用于完成核查与对账；您可以导出自己的结果、删除条目（删除后从任务中移除，存在历史版本时会自动恢复上一版），或停用全部 Key 来终止访问。',
  ],
];

export function ManualPage() {
  return (
    <>
      <PageHead title="用户手册" sub="以下六条是产品对用户的承诺（05 §1.7）" />
      <Card>
        {ITEMS.map(([title, body]) => (
          <div key={title} style={{ marginBottom: 14 }}>
            <h3 style={{ marginBottom: 4 }}>{title}</h3>
            <p className="muted">{body}</p>
          </div>
        ))}
      </Card>
    </>
  );
}
