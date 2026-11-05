/**
 * Evidence probe (03 §4.2–4.3).
 *
 * Runs on an evidence page. It reports three things the sidepanel cannot see
 * from the outside: page reachability signals, the content type, and whether
 * each `raw_key_text` fragment occurs in the page text.
 *
 * `raw_key_text` matching is deliberately a plain substring search:
 *
 *   - The fragments are often absurdly short (`2001`, `约12%`) and are not
 *     expected to be meaningful on their own (03 §4.3).
 *   - So: no tokenisation, no semantic matching, no word-boundary rules.
 *   - Exact match first; then a normalised pass (whitespace folded, full-width
 *     folded, zero-width removed, case folded). Normalisation is for comparison
 *     only — the page is never mutated.
 *   - Multiple occurrences are fine; a hit is a hit.
 */
(function (global) {
  'use strict';

  var SEL = global.MSFVSelectors || (typeof require === 'function' ? require('./selectors.js') : null);

  var ERROR_KEYWORDS = (SEL && SEL.errorKeywords) || ['502', 'Bad Gateway', '服务器错误', '找不到页面', '页面不存在', '访问出错'];
  var LOGIN_HINTS = (SEL && SEL.loginFormHints) || ['input[type=password]'];
  var DOWNLOAD_HINTS = (SEL && SEL.downloadUrlHints) || ['.pdf', '.docx', '.xlsx', '.zip'];

  function normalise(s) {
    return String(s || '')
      .replace(/[​-‍﻿]/g, '')   // zero-width
      .replace(/[！-～]/g, function (c) { // full-width ASCII → half-width
        return String.fromCharCode(c.charCodeAt(0) - 0xFEE0);
      })
      .replace(/\s+/g, ' ')
      .trim()
      .toLowerCase();
  }

  /** Substring search for every fragment; returns per-fragment booleans. */
  function hitRawKeyText(fragments, pageText) {
    var text = String(pageText || '');
    var flat = normalise(text);
    return (fragments || []).map(function (fragment) {
      var raw = String(fragment == null ? '' : fragment);
      if (raw.trim() === '') return false; // empty fragments never count
      if (text.indexOf(raw) >= 0) return true;
      return flat.indexOf(normalise(raw)) >= 0;
    });
  }

  /**
   * Classify the page (03 §4.2). `signals` lets the background script supply
   * navigation facts the content script cannot see (status code, downloads).
   */
  function classify(signals) {
    var s = signals || {};
    var contentType = s.contentType || document.contentType || 'text/html';
    var title = (document.title || '') + ' ' + (s.finalUrl || location.href);

    if (s.downloaded) return 'download';
    if (contentType && contentType.indexOf('html') < 0) return 'download';
    for (var d = 0; d < DOWNLOAD_HINTS.length; d++) {
      if (String(s.finalUrl || location.href).indexOf(DOWNLOAD_HINTS[d]) >= 0) return 'download';
    }
    if (typeof s.statusCode === 'number' && s.statusCode >= 500) return 'error';
    if (typeof s.statusCode === 'number' && s.statusCode >= 400) return 'error';

    var head = (document.body ? document.body.innerText || document.body.textContent : '').slice(0, 2000);
    var combined = title + ' ' + head;
    var keywordHits = ERROR_KEYWORDS.filter(function (kw) {
      return combined.toLowerCase().indexOf(String(kw).toLowerCase()) >= 0;
    });
    // A very short page that matches a keyword is not evidence of a real page.
    if (keywordHits.length > 0) return 'error_custom';

    for (var l = 0; l < LOGIN_HINTS.length; l++) {
      if (document.querySelector(LOGIN_HINTS[l])) return 'login_required';
    }

    // A root URL with nothing to match is the classic "redirected home" shape.
    if (s.redirectedToRoot && (s.hits || []).every(function (h) { return h === false; })) {
      return 'redirect_home';
    }
    return 'ok';
  }

  function summariseResult(hits) {
    if (!hits || hits.length === 0) {
      // 03 §4.3: no fragments at all → n/a, never "none". This must not trigger
      // the auto-unrelated rule.
      return { result: 'na', hits: 0, total: 0, hit_rate: null };
    }
    var valid = hits.length;
    var found = hits.filter(Boolean).length;
    if (found === valid) return { result: 'all', hits: found, total: valid, hit_rate: 1 };
    if (found === 0) return { result: 'none', hits: 0, total: valid, hit_rate: 0 };
    return { result: 'partial', hits: found, total: valid, hit_rate: found / valid };
  }

  function probe(payload) {
    var fragments = (payload && payload.raw_key_text) || [];
    var pageText = document.body ? (document.body.innerText || document.body.textContent || '') : '';
    var hits = hitRawKeyText(fragments, pageText);
    return {
      content_id: payload && payload.content_id,
      ready: document.readyState === 'complete' || document.readyState === 'interactive',
      contentType: document.contentType || 'text/html',
      hits: hits,
      result: summariseResult(hits),
      signals: {
        title: document.title || '',
        snippet: pageText.replace(/\s+/g, ' ').slice(0, 200),
      },
    };
  }

  var api = { probe: probe, classify: classify };

  var adapter = {
    hitRawKeyText: hitRawKeyText,
    summariseResult: summariseResult,
    classify: classify,
    normalise: normalise,
    probe: probe,
  };

  global.MSFVEvidenceProbe = adapter;
  if (typeof module === 'object' && module.exports) module.exports = adapter;

  if (typeof chrome !== 'undefined' && chrome.runtime && chrome.runtime.onMessage) {
    chrome.runtime.onMessage.addListener(function (msg, sender, sendResponse) {
      if (!msg || msg.__broker !== true) return undefined;
      if (msg.kind !== 'probe') return undefined;
      var out = probe(msg.payload);
      var signals = msg.payload && msg.payload.nav;
      out.page_state = classify(signals);
      sendResponse(out);
      return true;
    });
  }
})(typeof self !== 'undefined' ? self : this);
