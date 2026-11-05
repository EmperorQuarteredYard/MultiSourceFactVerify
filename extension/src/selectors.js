/**
 * Selector table, versioned (03 §2.2).
 *
 * Everything page-specific lives here and nowhere else: when the platform
 * changes its markup, this is the only file that needs a new version. Cards are
 * located by their title text (`Fact_ID`, `待改写事实点`), never by generated
 * class names such as `css-qifyub` or `ViewerCardTitle___Ajmjd`.
 *
 * Status: the table below is the 03 §2.2 draft, adopted on 2026-10-23 with the
 * understanding that it will be re-verified against the real platform. The
 * static demo page (`demo/platform.html`) reproduces exactly this structure so
 * the adapter can be exercised without the real site.
 */
(function (global) {
  'use strict';

  var SELECTORS = {
    version: 3,
    cards: {
      root: '.ant-pro-card',
      title: '.ant-pro-card-title span',
      body: '.ant-pro-card-body .content .llm-mt-8.llm-mb-3',
      // Card titles the adapter looks for, in the order they are probed.
      factIdTitle: 'Fact_ID',
      claimTitle: '待改写事实点',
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
    // Adoption radio values as the platform spells them.
    adoptionValues: {
      采纳: 'adopt',
      改写: 'rewrite',
      无法确定: 'undetermined',
      无需查证: 'no_need',
      语义不明: 'ambiguous',
    },
    // Failure page signals (03 §4.2). Kept here so ops can add a site rule
    // without touching the probe logic.
    errorKeywords: ['502', 'Bad Gateway', '服务器错误', '找不到页面', '页面不存在', '访问出错'],
    loginFormHints: ['input[type=password]', 'form[action*=login]'],
    downloadUrlHints: ['download.microsoft.com', '/download/', '.pdf', '.docx', '.xlsx', '.zip'],
  };

  global.MSFVSelectors = SELECTORS;

  if (typeof module === 'object' && module.exports) module.exports = SELECTORS;
})(typeof self !== 'undefined' ? self : this);
