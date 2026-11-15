/**
 * PageAdapter for the job platform (03 §2.2, 14 §2–§5).
 *
 * Runs as a content script on every page; it stays inert until asked to read
 * or write. All selectors come from `selectors.js`, so a markup change is a
 * selector-table change, not a code change.
 *
 * Two rules from the real extension (docs/design/14) are implemented here and
 * are the reason this file is longer than a setter:
 *
 *   - **Writing is verified** (§5): after each field is written, the current
 *     page value is compared with the expected one; a mismatch is rewritten,
 *     up to 3 attempts inside 3 seconds. A write that silently reverted would
 *     otherwise be reported as success and submitted as an empty form.
 *   - **Clicking is not submitting** (§4): after the submit button is clicked,
 *     one of five signals must appear within 3 seconds, otherwise the platform
 *     did not accept it and the local evidence display is kept.
 *
 * The React-controlled-component write path is the fiddly part (03 §2.2): the
 * native `value` setter is taken from the prototype and then `input` + `change`
 * are dispatched, otherwise React's synthetic state never updates and the value
 * silently reverts on the next render.
 */
(function (global) {
  'use strict';

  var SEL = global.MSFVSelectors || (typeof require === 'function' ? require('./selectors.js') : null);
  if (!SEL) return;

  function text(node) {
    return node ? String(node.textContent || '').replace(/\s+/g, ' ').trim() : '';
  }

  /** 14 §5: compare after folding line endings and trailing blanks. */
  function normaliseValue(s) {
    return String(s == null ? '' : s)
      .replace(/\r\n/g, '\n')
      .replace(/[ \t]+$/gm, '')
      .trim();
  }

  /**
   * 14 §5: the same URL must appear only once, compared after normalisation so
   * `https://a.com/x` and `https://a.com/x/` do not both get written.
   */
  function normaliseLinks(links) {
    var seen = {};
    var out = [];
    (links || []).forEach(function (raw) {
      var url = String(raw == null ? '' : raw).trim();
      if (!url) return;
      var key = url.replace(/\/+$/, '').toLowerCase();
      if (seen[key]) return;
      seen[key] = true;
      out.push(url);
    });
    return out;
  }

  /**
   * Title texts of one card (14 §1): the real platform's text node is
   * `.ant-pro-card-title span[style*="margin-left: 10px"]`; when that does not
   * resolve, fall back to every span in the title, then to the title container
   * itself. The fallback is what keeps the adapter working on the sample page
   * and under the test DOM.
   */
  function titlesOf(root) {
    var out = [];
    if (SEL.cards.titleText) {
      var exact = root.querySelectorAll(SEL.cards.titleText);
      for (var a = 0; a < exact.length; a++) out.push(text(exact[a]));
    }
    if (!out.length) {
      var spans = root.querySelectorAll(SEL.cards.title);
      for (var b = 0; b < spans.length; b++) out.push(text(spans[b]));
    }
    if (!out.length && SEL.cards.titleContainer) {
      var containers = root.querySelectorAll(SEL.cards.titleContainer);
      for (var c = 0; c < containers.length; c++) out.push(text(containers[c]));
    }
    return out.filter(function (t) { return t !== ''; });
  }

  /** Find the card whose title matches `title`. */
  function findCard(title) {
    var roots = document.querySelectorAll(SEL.cards.root);
    for (var i = 0; i < roots.length; i++) {
      var titles = titlesOf(roots[i]);
      for (var j = 0; j < titles.length; j++) {
        if (titles[j].indexOf(title) >= 0) return roots[i];
      }
    }
    return null;
  }

  function readField(title) {
    var found = findCard(title);
    if (!found) return null;
    var body = found.querySelector(SEL.cards.body);
    return body ? text(body) : null;
  }

  function candidateTitles() {
    var out = [];
    var roots = document.querySelectorAll(SEL.cards.root);
    for (var i = 0; i < roots.length; i++) {
      var titles = titlesOf(roots[i]);
      for (var j = 0; j < titles.length; j++) out.push(titles[j]);
    }
    return out;
  }

  /**
   * Every batch id visible in the page title/header, in document order.
   *
   * The header is the measured location (14 §1.1). The fallbacks exist only so
   * a markup change degrades to "still readable" instead of "silently the wrong
   * task"; they are capped so a huge page cannot make a read expensive.
   */
  function candidateTaskIds() {
    var out = [];
    var pattern = new RegExp(SEL.header.taskIdPattern, 'g');
    var limit = SEL.header.fallbackLimit || 200;
    var scanned = 0;

    function scan(textValue) {
      var m;
      pattern.lastIndex = 0;
      while ((m = pattern.exec(textValue)) !== null) {
        var id = 'batch' + m[1];
        if (out.indexOf(id) < 0) out.push(id);
      }
    }

    var titles = SEL.header.title ? document.querySelectorAll(SEL.header.title) : [];
    for (var i = 0; i < titles.length; i++) scan(text(titles[i]));

    if (!out.length && SEL.header.fallbacks) {
      for (var f = 0; f < SEL.header.fallbacks.length && scanned < limit; f++) {
        var nodes = document.querySelectorAll(SEL.header.fallbacks[f]);
        for (var n = 0; n < nodes.length && scanned < limit; n++) {
          scanned += 1;
          scan(text(nodes[n]));
        }
        if (out.length) break;
      }
    }
    return out;
  }

  /**
   * The task id for this panel (B1: it is the platform's own identifier).
   *
   * Order: page header → the sample page's data attribute → `/task/<id>` in the
   * URL. Two different ids in the header is a markup the adapter does not
   * understand, so it returns null instead of picking one; the caller logs
   * `candidateTaskIds()` and refuses to submit.
   */
  function readTaskId() {
    var found = candidateTaskIds();
    if (found.length === 1) return found[0];
    if (found.length > 1) return null;

    var attr = document.querySelector('[data-msfv-task-id]');
    if (attr) return attr.getAttribute('data-msfv-task-id');
    var m = /\/task\/([A-Za-z0-9_-]+)/.exec(location.pathname + location.hash);
    return m ? m[1] : null;
  }

  function readFactId() {
    return readField(SEL.cards.factIdTitle);
  }

  function readClaim() {
    return readField(SEL.cards.claimTitle);
  }

  function isReady() {
    return !!(readFactId() && readClaim());
  }

  // ---- Writing ------------------------------------------------------------

  /**
   * Set a value the way React expects: native setter + input + change.
   * Returns false when the element is missing (the caller reports which fields
   * failed rather than throwing mid-write).
   */
  function setReactValue(el, value) {
    if (!el) return false;
    var proto = el.tagName === 'TEXTAREA' ? global.HTMLTextAreaElement.prototype
      : global.HTMLInputElement.prototype;
    var setter = Object.getOwnPropertyDescriptor(proto, 'value');
    if (setter && setter.set) setter.set.call(el, value);
    else el.value = value;
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
    return true;
  }

  /** The business enum → the label the platform shows (14 §2). */
  var ADOPTION_LABEL = {
    adopt: '采纳',
    rewrite: '改写',
    undetermined: '无法确定',
    no_need: '无需查证',
    ambiguous: '语义不明',
  };

  function adoptionMatches(candidate, wanted) {
    if (!candidate || !wanted) return false;
    var label = ADOPTION_LABEL[wanted] || '';
    return candidate === wanted || (label !== '' && candidate === label);
  }

  function currentAdoption() {
    var radios = document.querySelectorAll(SEL.fields.adoptionStatus);
    for (var i = 0; i < radios.length; i++) {
      if (radios[i].checked) return radios[i].value || '';
    }
    return '';
  }

  function valueOf(selector) {
    var el = document.querySelector(selector);
    return el ? String(el.value == null ? '' : el.value) : null;
  }

  /** Write every field once and report which elements were missing. */
  function writeOnce(result) {
    var failed = [];

    if (result.adoption_status) {
      var radios = document.querySelectorAll(SEL.fields.adoptionStatus);
      var wanted = ADOPTION_LABEL[result.adoption_status] || result.adoption_status;
      var hit = null;
      for (var i = 0; i < radios.length; i++) {
        var value = radios[i].value || '';
        var label = radios[i].parentElement ? text(radios[i].parentElement) : '';
        if (adoptionMatches(value, result.adoption_status) ||
            adoptionMatches(value, wanted) ||
            adoptionMatches(label, result.adoption_status) ||
            adoptionMatches(label, wanted)) {
          hit = radios[i];
          break;
        }
      }
      if (hit) {
        // 14 §2: clicking the label is the stable path for React radios; the
        // input click keeps plain-DOM pages (and the test stub) working too.
        if (hit.parentElement && typeof hit.parentElement.click === 'function') hit.parentElement.click();
        hit.click();
        hit.dispatchEvent(new Event('change', { bubbles: true }));
      } else {
        failed.push('adoption_status');
      }
    }

    // The rewrite box is only written for `rewrite` (02 §1.1, 14 §2).
    if (result.adoption_status === 'rewrite') {
      if (!setReactValue(document.querySelector(SEL.fields.rewrittenClaim), result.rewritten_claim || '')) {
        failed.push('rewritten_claim');
      }
    }

    if (!setReactValue(document.querySelector(SEL.fields.explanation), result.explanation || '')) {
      failed.push('explanation');
    }

    var links = normaliseLinks(result.links).join('\n');
    if (!setReactValue(document.querySelector(SEL.fields.evidenceLinks), links)) {
      failed.push('evidence_links');
    }

    return failed;
  }

  /**
   * 14 §5: compare every expected field with the page as it stands now.
   * Returns the list of mismatched field names (empty means the write stuck).
   */
  function verifyWrite(result) {
    var bad = [];

    if (result.adoption_status) {
      if (!adoptionMatches(currentAdoption(), result.adoption_status)) bad.push('adoption_status');
    }
    if (result.adoption_status === 'rewrite') {
      var rewritten = valueOf(SEL.fields.rewrittenClaim);
      if (rewritten == null || normaliseValue(rewritten) !== normaliseValue(result.rewritten_claim || '')) {
        bad.push('rewritten_claim');
      }
    }
    var explanation = valueOf(SEL.fields.explanation);
    if (explanation == null || normaliseValue(explanation) !== normaliseValue(result.explanation || '')) {
      bad.push('explanation');
    }
    var links = valueOf(SEL.fields.evidenceLinks);
    if (links == null || normaliseValue(links) !== normaliseValue(normaliseLinks(result.links).join('\n'))) {
      bad.push('evidence_links');
    }
    return bad;
  }

  /**
   * Write once, then verify (14 §5). The synchronous form is what the tests and
   * the message bridge use for the first attempt; `writeVerified` adds retries.
   */
  function writeResult(result) {
    var missing = writeOnce(result);
    if (missing.length) return { ok: false, failed: missing };
    var bad = verifyWrite(result);
    return { ok: bad.length === 0, failed: bad };
  }

  /**
   * Write with re-verification: up to `attempts` (default 3) tries inside
   * `timeoutMs` (default 3000). Resolves with `{ ok, failed, attempts }`.
   */
  function writeVerified(result, opts) {
    var o = opts || {};
    var attempts = o.attempts || 3;
    var timeoutMs = o.timeoutMs || 3000;
    var intervalMs = o.intervalMs || 150;
    var deadline = Date.now() + timeoutMs;
    var made = 0;

    return new Promise(function (resolve) {
      function attempt() {
        made += 1;
        var missing = writeOnce(result);
        if (missing.length) return resolve({ ok: false, failed: missing, attempts: made });
        var bad = verifyWrite(result);
        if (!bad.length) return resolve({ ok: true, failed: [], attempts: made });
        if (made >= attempts || Date.now() >= deadline) {
          return resolve({ ok: false, failed: bad, attempts: made });
        }
        setTimeout(attempt, intervalMs);
      }
      attempt();
    });
  }

  // ---- Submitting ---------------------------------------------------------

  function findButton(label) {
    // 14 §3: text matching first, but prefer the platform's own button classes
    // so a same-labelled button elsewhere on the page is not clicked.
    var preferred = document.querySelectorAll('button.submit-btn.primary-submit, button.submit-btn');
    for (var p = 0; p < preferred.length; p++) {
      if (text(preferred[p]) === label) return preferred[p];
    }
    var buttons = document.querySelectorAll('button');
    for (var i = 0; i < buttons.length; i++) {
      if (text(buttons[i]) === label) return buttons[i];
    }
    return null;
  }

  function isBusy(btn) {
    if (!btn) return false;
    if (btn.disabled) return true;
    var cls = typeof btn.className === 'string' ? btn.className : '';
    if (/loading/.test(cls)) return true;
    return !!(btn.querySelector && btn.querySelector('.anticon-loading, .ant-spin, .ant-btn-loading-icon'));
  }

  function feedbackCount() {
    var nodes = document.querySelectorAll(
      '.ant-message, .ant-notification, .ant-alert, .ant-modal-confirm, [class*="toast"], [role="alert"]');
    return nodes ? nodes.length : 0;
  }

  /**
   * Snapshot the submit state so `submitLanded` can compare it (14 §4).
   * `button` is whichever submit button is on screen.
   */
  function captureSubmitState() {
    var btn = findButton(SEL.buttons.submitContinue) || findButton(SEL.buttons.submitStop);
    return {
      present: !!btn,
      label: btn ? text(btn) : '',
      busy: isBusy(btn),
      feedback: feedbackCount(),
      explanation: valueOf(SEL.fields.explanation) || '',
      links: valueOf(SEL.fields.evidenceLinks) || '',
    };
  }

  /** 14 §4: any one of the five signals means the platform accepted the click. */
  function submitLanded(prev, now) {
    if (!prev) return false;
    if (prev.present && !now.present) return true;                       // 1 按钮消失
    if (!prev.busy && now.busy) return true;                             // 2 变忙
    if (prev.present && now.present && prev.label !== now.label) return true; // 3 文案变化
    if (now.feedback > prev.feedback) return true;                       // 4 反馈元素
    var cleared = normaliseValue(prev.explanation) !== '' || normaliseValue(prev.links) !== '';
    if (cleared && normaliseValue(now.explanation) === '' && normaliseValue(now.links) === '') return true; // 5 表单清空
    return false;
  }

  function clickSubmitAndContinue() {
    var btn = findButton(SEL.buttons.submitContinue);
    if (!btn) return false;
    btn.click();
    return true;
  }

  function clickSubmitAndStop() {
    var btn = findButton(SEL.buttons.submitStop);
    if (!btn) return false;
    btn.click();
    return true;
  }

  /**
   * Click, then poll for the effect (14 §4). Resolves
   * `{ ok, reason?, snapshot }`; never rejects.
   */
  function submitAndWait(kind, opts) {
    var o = opts || {};
    var timeoutMs = o.timeoutMs || 3000;
    var intervalMs = o.intervalMs || 100;
    var previous = captureSubmitState();
    var clicked = kind === 'stop' ? clickSubmitAndStop() : clickSubmitAndContinue();
    if (!clicked) return Promise.resolve({ ok: false, reason: 'button_not_found' });

    return new Promise(function (resolve) {
      var deadline = Date.now() + timeoutMs;
      function tick() {
        var now = captureSubmitState();
        if (submitLanded(previous, now)) return resolve({ ok: true, snapshot: now });
        if (Date.now() >= deadline) return resolve({ ok: false, reason: 'no_change', snapshot: now });
        setTimeout(tick, intervalMs);
      }
      setTimeout(tick, intervalMs);
    });
  }

  // ---- Watching -----------------------------------------------------------

  /**
   * MutationObserver + a 2s fallback poll (03 §7.2 step 5). Returns an
   * unsubscribe function.
   */
  function watchClaimChange(cb) {
    var last = readFactId();
    var observer = new MutationObserver(function () {
      var now = readFactId();
      if (now && now !== last) {
        last = now;
        cb(now);
      }
    });
    observer.observe(document.body, { childList: true, subtree: true, characterData: true });
    var timer = setInterval(function () {
      var now = readFactId();
      if (now && now !== last) {
        last = now;
        cb(now);
      }
    }, 2000);
    return function () {
      observer.disconnect();
      clearInterval(timer);
    };
  }

  var adapter = {
    version: SEL.version,
    readTaskId: readTaskId,
    candidateTaskIds: candidateTaskIds,
    readFactId: readFactId,
    readClaim: readClaim,
    writeResult: writeResult,
    writeVerified: writeVerified,
    verifyWrite: verifyWrite,
    normaliseLinks: normaliseLinks,
    normaliseValue: normaliseValue,
    currentAdoption: currentAdoption,
    captureSubmitState: captureSubmitState,
    submitLanded: submitLanded,
    submitAndWait: submitAndWait,
    clickSubmitAndContinue: clickSubmitAndContinue,
    clickSubmitAndStop: clickSubmitAndStop,
    isReady: isReady,
    watchClaimChange: watchClaimChange,
    candidateTitles: candidateTitles,
  };

  global.MSFVPageAdapter = adapter;

  // ---- Content-script bridge (extension runtime only) ---------------------

  if (typeof chrome !== 'undefined' && chrome.runtime && chrome.runtime.onMessage) {
    chrome.runtime.onMessage.addListener(function (msg, sender, sendResponse) {
      if (!msg || msg.__broker !== true) return undefined;
      var handler = api[msg.kind];
      if (!handler) return undefined;
      var out = handler(msg.payload || {});
      // Async handlers (write-with-verification, submit-and-wait) resolve later.
      if (out && typeof out.then === 'function') {
        out.then(function (v) { sendResponse(v); }, function (e) { sendResponse({ ok: false, error: String(e) }); });
        return true;
      }
      sendResponse(out);
      return true;
    });
  }

  var api = {
    ready: function () {
      // `candidate_titles` is what the panel logs when a selector stops
      // matching (03 §2.2: "失效时日志输出所有候选标题"), so a markup change is
      // diagnosable from the panel without opening devtools.
      return {
        ready: isReady(), task_id: readTaskId(), fact_id: readFactId(), claim: readClaim(),
        candidate_titles: candidateTitles(), candidate_task_ids: candidateTaskIds(),
        selector_version: SEL.version,
      };
    },
    read: function () {
      return { task_id: readTaskId(), fact_id: readFactId(), claim: readClaim() };
    },
    write: function (payload) {
      return writeVerified(payload || {});
    },
    // Writing without waiting for the platform: used by the sample pane.
    writeNow: function (payload) {
      return writeResult(payload || {});
    },
    continue: function () { return submitAndWait('continue'); },
    stop: function () { return submitAndWait('stop'); },
  };

  if (typeof module === 'object' && module.exports) module.exports = adapter;
})(typeof self !== 'undefined' ? self : this);
