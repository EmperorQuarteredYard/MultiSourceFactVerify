/**
 * PageAdapter for the job platform (03 §2.2).
 *
 * Runs as a content script on every page; it stays inert until asked to read
 * or write. All selectors come from `selectors.js`, so a markup change is a
 * selector-table change, not a code change.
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

  /** Find the card whose title matches `title`. */
  function findCard(title) {
    var roots = document.querySelectorAll(SEL.cards.root);
    for (var i = 0; i < roots.length; i++) {
      var titles = roots[i].querySelectorAll(SEL.cards.title);
      for (var j = 0; j < titles.length; j++) {
        if (text(titles[j]).indexOf(title) >= 0) return roots[i];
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
      var titles = roots[i].querySelectorAll(SEL.cards.title);
      for (var j = 0; j < titles.length; j++) {
        var t = text(titles[j]);
        if (t) out.push(t);
      }
    }
    return out;
  }

  function readTaskId() {
    // The platform keeps the task id in the URL (/task/208272) when there is no
    // explicit field; the demo page also exposes it as a data attribute.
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

  function writeResult(result) {
    var failed = [];

    if (result.adoption_status) {
      var radios = document.querySelectorAll(SEL.fields.adoptionStatus);
      var wanted = SEL.adoptionValues[result.adoption_status] || result.adoption_status;
      var hit = null;
      for (var i = 0; i < radios.length; i++) {
        var value = radios[i].value || '';
        var label = radios[i].parentElement ? text(radios[i].parentElement) : '';
        if (value === wanted || SEL.adoptionValues[label] === wanted || label === result.adoption_status) {
          hit = radios[i];
          break;
        }
      }
      if (hit) {
        hit.click();
        hit.dispatchEvent(new Event('change', { bubbles: true }));
      } else {
        failed.push('adoption_status');
      }
    }

    // The rewrite box is only written for `rewrite` (02 §1.1).
    if (result.adoption_status === 'rewrite') {
      if (!setReactValue(document.querySelector(SEL.fields.rewrittenClaim), result.rewritten_claim || '')) {
        failed.push('rewritten_claim');
      }
    }

    if (!setReactValue(document.querySelector(SEL.fields.explanation), result.explanation || '')) {
      failed.push('explanation');
    }

    var links = (result.links || []).join('\n');
    if (!setReactValue(document.querySelector(SEL.fields.evidenceLinks), links)) {
      failed.push('evidence_links');
    }

    return { ok: failed.length === 0, failed: failed };
  }

  function findButton(label) {
    var buttons = document.querySelectorAll('button');
    for (var i = 0; i < buttons.length; i++) {
      if (text(buttons[i]) === label) return buttons[i];
    }
    return null;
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
    readFactId: readFactId,
    readClaim: readClaim,
    writeResult: writeResult,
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
      sendResponse(handler(msg.payload));
      return true;
    });
  }

  var api = {
    ready: function () {
      return { ready: isReady(), task_id: readTaskId(), fact_id: readFactId(), claim: readClaim() };
    },
    read: function () {
      return { task_id: readTaskId(), fact_id: readFactId(), claim: readClaim() };
    },
    write: function (payload) {
      return writeResult(payload || {});
    },
    continue: function () { return { ok: clickSubmitAndContinue() }; },
    stop: function () { return { ok: clickSubmitAndStop() }; },
  };

  if (typeof module === 'object' && module.exports) module.exports = adapter;
})(typeof self !== 'undefined' ? self : this);
