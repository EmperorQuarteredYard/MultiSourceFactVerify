/**
 * Selector table, versioned (03 §2.2, 14 §1–§3).
 *
 * Everything page-specific lives here and nowhere else: when the platform
 * changes its markup, this is the only file that needs a new version. Cards are
 * located by their title text (`Fact_ID`, `待改写事实点`), never by generated
 * class names such as `css-qifyub` or `ViewerCardTitle___Ajmjd`.
 *
 * Status: the card/field/button table was verified against the extension that
 * actually runs on the job platform and is recorded in
 * `docs/design/14-作业平台DOM结构.md`. The list-valued signal rules (error
 * keywords, login hints, download paths) are the 03 §4.2 defaults, not
 * observations about the platform.
 */
(function (global) {
  'use strict';

  var SELECTORS = {
    version: 5,
    // 14 §1.1: the task id lives in the page header title text, e.g.
    // `快速模式自动化评测-事实校验主需_batch38_703_1113_万象`. Both the prefix and
    // the suffixes change per batch, so only the `_batch<token>_` span is
    // matched. `data-spm-anchor-id` and classes like `css-qifyub` are generated
    // and must not be selected on.
    header: {
      title: '.ant-page-header-heading-title',
      // Last-resort containers. They are scanned in document order, capped, and
      // only when `header.title` finds nothing.
      fallbacks: ['h1', 'h2', 'h3', '[class*="page-title"]', '[class*="heading-title"]'],
      fallbackLimit: 200,
      taskIdPattern: '_batch([0-9A-Za-z]+)_',
    },
    cards: {
      root: '.ant-pro-card',
      // 14 §1: the container, and the text node inside it. `titleText` is tried
      // first; `title` (every span) and `titleContainer` are fallbacks so the
      // adapter still works when the platform drops the inline style.
      titleContainer: '.ant-pro-card-title',
      title: '.ant-pro-card-title span',
      titleText: '.ant-pro-card-title span[style*="margin-left: 10px"]',
      body: '.ant-pro-card-body .content .llm-mt-8.llm-mb-3',
      // Card titles the adapter looks for, in the order they are probed.
      factIdTitle: 'Fact_ID',
      claimTitle: '待改写事实点',
      queryTitle: '完整Query',
    },
    fields: {
      adoptionStatus: '#adoption_status input[type=radio]',
      rewrittenClaim: '#rewritten_fact',
      explanation: '#verification_explanation',
      evidenceLinks: '#evidence_link',
    },
    buttons: {
      submitContinue: '提交并继续抢单',
      submitStop: '提交并停止抢单',
    },
    // 14 §2: the radio `value` on the platform is the Chinese label itself, not
    // an enum. The business values stay English; the mapping happens here.
    adoptionValues: {
      adopt: '采纳',
      rewrite: '改写',
      undetermined: '无法确定',
      no_need: '无需查证',
      ambiguous: '语义不明',
    },
    // Failure page signals (03 §4.2). Kept here so ops can add a site rule
    // without touching the probe logic.
    errorKeywords: ['502', 'Bad Gateway', '服务器错误', '找不到页面', '页面不存在', '访问出错'],
    loginFormHints: ['input[type=password]', 'form[action*=login]'],
    downloadUrlHints: ['download.microsoft.com', '/download/', '.pdf', '.docx', '.xlsx', '.zip'],
    // 14 §7: these hosts either require a login or render with JS, so the page
    // can never be fetched as text. Reachable = pass; do not compare content.
    passThroughHosts: [
      'docs.microsoft.com', 'learn.microsoft.com', 'sharepoint.com',
      'onedrive.live.com', 'login.microsoftonline.com',
    ],
  };

  global.MSFVSelectors = SELECTORS;

  if (typeof module === 'object' && module.exports) module.exports = SELECTORS;
})(typeof self !== 'undefined' ? self : this);
