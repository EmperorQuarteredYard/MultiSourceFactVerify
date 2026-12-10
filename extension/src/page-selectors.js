// 选择器表（03 §3.2 / §4）。版本递增代表结构变更；服务端可整体下发替换。
export const SELECTORS_VERSION = 5;

export const DEFAULT_SELECTORS = {
  version: SELECTORS_VERSION,
  header: {
    title: '.ant-page-header-heading-title',
    fallbacks: ['h1', 'h2', 'h3', "[class*='page-title']", "[class*='heading-title']"],
    fallbackLimit: 200,
    taskIdPattern: '_batch([0-9A-Za-z]+)_',
  },
  cards: {
    root: '.ant-pro-card',
    title: '.ant-pro-card-title',
    titleText: ".ant-pro-card-title span[style*='margin-left: 10px']",
    body: '.ant-pro-card-body .content .llm-mt-8.llm-mb-3',
    factIdTitle: 'Fact_ID',
    taskTitle: '待改写事实点',
    queryTitle: '完整Query',
  },
  fields: {
    adoptionStatus: '#adoption_status input[type=radio]',
    rewrittenText: '#rewritten_fact',
    explanation: '#verification_explanation',
    evidenceLinks: '#evidence_link',
  },
  buttons: { submitContinue: '提交并继续抢单', submitStop: '提交并停止抢单' },
};

/** 页面侧只认中文原文；枚举与中文在适配器里做一层映射（03 §3.3）。 */
export const ADOPTION_TO_CHINESE = {
  adopt: '采纳',
  rewrite: '改写',
  undetermined: '无法确定',
  no_need: '无需查证',
  ambiguous: '语义不明',
};

export const CHINESE_TO_ADOPTION = Object.fromEntries(
  Object.entries(ADOPTION_TO_CHINESE).map(([en, zh]) => [zh, en]),
);

/** 标题归一：连续空白折成一个空格、首尾去空白。 */
export function normalizeTitle(text) {
  return String(text ?? '').replace(/\s+/g, ' ').trim();
}

/** 标题匹配：本仓库适配器用包含匹配（更宽松），实测版是全等（03 §3.2）。 */
export function titleMatches(candidate, expected) {
  return normalizeTitle(candidate).includes(normalizeTitle(expected));
}
