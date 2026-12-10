// 枚举与用户态映射：与服务端 00 §2 / 04 §7.2 保持同一口径。
// 服务端负责筛选，前端只负责展示，不在本地过滤（04 §7.2）。

export type UserState = 'processing' | 'pending' | 'done' | 'archived';
export type Rigor = 'full' | 'norm' | 'lite';

const STATE_BY_STATUS: Record<string, UserState> = {
  verify_queued: 'processing',
  verify_processing: 'processing',
  verify_retry_wait: 'processing',
  verify_ready: 'processing',
  verify_failed: 'pending',
  verify_blocked: 'pending',
  confirm_queued: 'pending',
  confirm_processing: 'pending',
  confirm_retry: 'pending',
  finish: 'done',
  ignore: 'archived',
};

export const USER_STATES: UserState[] = ['processing', 'pending', 'done', 'archived'];

export const STATE_LABELS: Record<UserState, string> = {
  processing: '处理中',
  pending: '待处理',
  done: '已完成',
  archived: '已归档',
};

export const STATUS_LABELS: Record<string, string> = {
  verify_queued: '排队核查',
  verify_processing: '核查中',
  verify_retry_wait: '等待重试',
  verify_ready: '核查完成',
  verify_failed: '核查失败',
  verify_blocked: '余额不足已暂停',
  confirm_queued: '待人工确认',
  confirm_processing: '确认中',
  confirm_retry: '待重新回填',
  finish: '已完成',
  ignore: '已归档',
};

export const ADOPTION_LABELS: Record<string, string> = {
  adopt: '采纳',
  rewrite: '改写',
  undetermined: '无法确定',
  no_need: '无需查证',
  ambiguous: '语义不明',
};

export const RIGOR_LABELS: Record<Rigor, string> = { full: '严谨', norm: '标准', lite: '简洁' };

export const STAGE_LABELS: Record<string, string> = {
  running: '运行中',
  paused: '已暂停',
  cancelling: '停止中',
  finished: '已完成',
  cancelled: '已取消',
};

export const LEDGER_TYPE_LABELS: Record<string, string> = {
  recharge: '充值',
  consume: '消费',
  grant: '赠送',
  refund: '退款',
};

export const FEEDBACK_LABELS: Record<string, string> = {
  related: '相关',
  unrelated: '无关',
  unreviewed: '未反馈',
  copilot_related: '助手标记相关',
  copilot_unrelated: '助手标记无关',
};

export const LOW_LEVEL_LABELS: Record<string, string> = {
  none: '正常',
  warn: '偏低',
  critical: '不足',
};

export function stateForStatus(status: string): UserState | '' {
  return STATE_BY_STATUS[status] ?? '';
}

export function statusLabel(status: string): string {
  return STATUS_LABELS[status] ?? status;
}

export function adoptionLabel(status: string | null | undefined): string {
  if (!status) return '—';
  return ADOPTION_LABELS[status] ?? status;
}

export function stageLabel(stage: string): string {
  return STAGE_LABELS[stage] ?? stage;
}

export function ledgerTypeLabel(type: string): string {
  return LEDGER_TYPE_LABELS[type] ?? type;
}

export function feedbackLabel(feedback: string): string {
  return FEEDBACK_LABELS[feedback] ?? feedback;
}

export const ALL_RIGORS: Rigor[] = ['full', 'norm', 'lite'];

/** `lite` 仅 cobuilder 可用；服务端仍会再校验一次（04 §5）。 */
export function rigorsFor(authority: string | undefined, rigors?: string[]): Rigor[] {
  const serverSide = (rigors ?? []).filter((r): r is Rigor => ALL_RIGORS.includes(r as Rigor));
  if (serverSide.length) return serverSide;
  return authority === 'cobuilder' ? ALL_RIGORS : ['full', 'norm'];
}

export function canUseRigor(authority: string | undefined, rigor: string): boolean {
  return rigorsFor(authority).includes(rigor as Rigor);
}

/** 管理端入口只对 role=admin 展示；服务端另有 403。 */
export function isAdmin(role: string | undefined): boolean {
  return role === 'admin';
}
