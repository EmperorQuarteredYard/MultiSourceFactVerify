/**
 * Panel ↔ page bridge (03 §2.1, §4.6, §6).
 *
 * The side panel is a separate document from the job platform, and in the
 * extension it is a separate *origin* (`chrome-extension://`). Everything that
 * has to cross that line goes through this file:
 *
 *   - **Real mode**: ask the background worker to relay to the content scripts
 *     (`claim-adapter` on the job platform, `evidence-probe` on an evidence
 *     page). The worker also owns tab groups and the navigation facts the
 *     content script cannot see.
 *   - **Demo mode**: the sample page is an iframe of the same extension origin,
 *     so it is driven directly; probing is a local substring match against the
 *     sample page text.
 *
 * The rest of the panel only sees four operations, each returning a promise, so
 * no call site has to care which mode it is in:
 *
 *   page.read()                    → { task_id, fact_id, claim }
 *   page.write(result)             → { ok, failed[], attempts }
 *   page.submit('continue'|'stop') → { ok, reason? }
 *   page.probe({ content_id, link, raw_key_text }) → { state, hit, detail }
 *
 * `state` is the first-layer verdict of 03 §4.2; `hit` is the second layer.
 */
(function (global) {
  'use strict';

  function hasRuntime() {
    return typeof chrome !== 'undefined' && chrome.runtime && typeof chrome.runtime.sendMessage === 'function';
  }

  /** Promise wrapper around the broker protocol; rejects on `ok: false`. */
  function broker(msg) {
    return new Promise(function (resolve, reject) {
      chrome.runtime.sendMessage(Object.assign({ __broker: true }, msg), function (reply) {
        var err = chrome.runtime.lastError;
        if (err) return reject(new Error(err.message || String(err)));
        if (!reply) return reject(new Error('background 无响应'));
        if (reply.ok === false) return reject(new Error(reply.error || 'background 返回失败'));
        resolve(reply);
      });
    });
  }

  // ---- Demo mode ----------------------------------------------------------

  var demoCache = {}; // link → { at, value }

  function demoPage(opts) {
    var o = opts || {};
    var frame = typeof o.frame === 'function' ? o.frame() : o.frame;
    function adapter() {
      if (!frame || !frame.contentWindow) return null;
      try {
        return frame.contentWindow.MSFVPageAdapter || null;
      } catch (e) {
        return null;
      }
    }
    function probeApi() {
      return global.MSFVEvidenceProbe || null;
    }

    return {
      read: function () {
        var a = adapter();
        if (!a) return Promise.resolve({});
        try {
          return Promise.resolve({ task_id: a.readTaskId(), fact_id: a.readFactId(), claim: a.readClaim() });
        } catch (e) {
          return Promise.resolve({});
        }
      },
      write: function (result) {
        var a = adapter();
        if (!a) return Promise.resolve({ ok: false, failed: ['adapter'], attempts: 0 });
        try {
          var res = a.writeResult(result);
          return Promise.resolve(Object.assign({ attempts: 1 }, res));
        } catch (e) {
          return Promise.resolve({ ok: false, failed: ['adapter'], attempts: 1, error: String(e) });
        }
      },
      submit: function (kind) {
        var a = adapter();
        if (!a) return Promise.resolve({ ok: false, reason: 'adapter' });
        try {
          var ok = kind === 'stop' ? a.clickSubmitAndStop() : a.clickSubmitAndContinue();
          if (ok && frame && frame.contentWindow && typeof frame.contentWindow.advanceFact === 'function' &&
              kind !== 'stop') {
            // The sample page cycles facts on submit; do it here because the
            // iframe's own handler is the click above and this keeps the
            // advance synchronous with the panel's expectation.
            frame.contentWindow.advanceFact();
          }
          return Promise.resolve({ ok: ok, reason: ok ? null : 'button_not_found' });
        } catch (e) {
          return Promise.resolve({ ok: false, reason: String(e) });
        }
      },
      probe: function (req) {
        var p = probeApi();
        if (!p) return Promise.resolve({ state: 'ok', hit: null, detail: 'probe 未加载' });
        var cacheKey = String(req.link || '');
        var cached = demoCache[cacheKey];
        if (cached && Date.now() - cached.at < 5 * 60 * 1000) return Promise.resolve(cached.value);
        // Demo: the evidence page's text is not readable cross-document without
        // CORS, so the sample page's own text (cards 1/2/4) stands in for it.
        var pageText = '';
        try {
          pageText = frame && frame.contentWindow ? (frame.contentWindow.document.body.innerText || '') : '';
        } catch (e) { pageText = ''; }
        var raw = (req.raw_key_text || []).filter(function (s) { return String(s).trim() !== ''; });
        var hits = p.hitRawKeyText(raw, pageText);
        var value = {
          state: 'ok',
          hit: p.summariseResult(raw.length ? hits : []),
          detail: '样例页正文',
        };
        demoCache[cacheKey] = { at: Date.now(), value: value };
        return Promise.resolve(value);
      },
    };
  }

  // ---- Real mode ----------------------------------------------------------

  function livePage(opts) {
    var o = opts || {};
    /** Returns the bound target tab id, or null when the panel has none yet. */
    var tabIdOf = typeof o.tabId === 'function' ? o.tabId : function () { return o.tabId; };

    function withTab(fn) {
      var id = tabIdOf();
      if (id == null) return Promise.reject(new Error('没有绑定的目标标签页'));
      return Promise.resolve(fn(id));
    }

    function envelope(kind, payload) {
      return { __broker: true, kind: kind, payload: payload };
    }

    return {
      read: function () {
        return withTab(function (id) {
          return broker({ kind: 'relay', tabId: id, envelope: envelope('read', {}) })
            .then(function (r) { return r.reply || {}; });
        });
      },
      write: function (result) {
        return withTab(function (id) {
          // 03 §7.2 step 4: bring the target tab forward before writing.
          return broker({ kind: 'focus-tab', tabId: id })
            .catch(function () { /* focus is best-effort */ })
            .then(function () { return broker({ kind: 'relay', tabId: id, envelope: envelope('write', result) }); })
            .then(function (r) { return r.reply || { ok: false, failed: ['no_reply'] }; });
        });
      },
      submit: function (kind) {
        return withTab(function (id) {
          return broker({ kind: 'relay', tabId: id, envelope: envelope(kind === 'stop' ? 'stop' : 'continue', {}) })
            .then(function (r) { return r.reply || { ok: false, reason: 'no_reply' }; });
        });
      },
      probe: function (req) {
        var id = tabIdOf();
        if (id == null) return Promise.resolve({ state: 'ok', hit: null, detail: '未绑定目标标签页' });
        return broker({ kind: 'probe-evidence', tabId: id, contentId: req.content_id, rawKeyText: req.raw_key_text })
          .then(function (r) {
            return {
              state: r.page_state || 'ok',
              hit: r.result || null,
              detail: r.signals && r.signals.title ? r.signals.title : '',
            };
          })
          .catch(function (e) {
            // The tab is gone or the probe refused: report a reachability
            // failure rather than pretending the evidence is fine.
            return { state: 'error', hit: null, detail: String(e && e.message ? e.message : e) };
          });
      },
    };
  }

  function make(opts) {
    var o = opts || {};
    var mode = o.mode === 'live' ? 'live' : 'demo';
    if (mode === 'live' && hasRuntime()) return livePage(o);
    return demoPage(o);
  }

  var api = { make: make, mode: null };
  global.MSFVPageBridge = api;
  if (typeof module === 'object' && module.exports) module.exports = api;
})(typeof globalThis !== 'undefined' ? globalThis
  : typeof self !== 'undefined' ? self : this);
