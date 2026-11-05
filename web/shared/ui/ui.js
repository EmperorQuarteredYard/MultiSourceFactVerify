/**
 * Shared UI helpers: element builder, formatters, status/evidence rendering,
 * dialogs, toasts and a hash router. No framework, no build step.
 *
 * The evidence-line renderer implements 03 §4.5: colour comes from CSS
 * variables, and every colour state also carries an icon + text label.
 */
(function (global, factory) {
  if (typeof module === 'object' && module.exports) module.exports = factory();
  else global.MSFV = global.MSFV || {}, global.MSFV.ui = factory();
})(typeof self !== 'undefined' ? self : this, function () {
  'use strict';

  // ---- Element builder ----------------------------------------------------

  /**
   * h('div.card', {onclick, attrs}, [children])
   *
   * Tag spec accepts `tag.class.class#id`. Children may be strings, nodes,
   * arrays, or falsy (skipped).
   */
  function h(spec, props, children) {
    var parts = String(spec || 'div').split(/([.#])/);
    var tag = parts[0] || 'div';
    var el = document.createElement(tag);
    for (var i = 1; i < parts.length; i += 2) {
      var kind = parts[i];
      var name = parts[i + 1];
      if (!name) continue;
      if (kind === '.') el.classList.add(name);
      else el.id = name;
    }
    props = props || {};
    for (var key in props) {
      if (!Object.prototype.hasOwnProperty.call(props, key)) continue;
      var value = props[key];
      if (value === undefined || value === null || value === false) continue;
      if (key === 'class') el.className += (el.className ? ' ' : '') + value;
      else if (key === 'dataset') Object.assign(el.dataset, value);
      else if (key === 'style' && typeof value === 'object') Object.assign(el.style, value);
      else if (key === 'text') el.textContent = String(value);
      else if (key === 'html') el.innerHTML = value;
      else if (key.slice(0, 2) === 'on' && typeof value === 'function') {
        el.addEventListener(key.slice(2).toLowerCase(), value);
      } else if (key in el && key !== 'list' && typeof value !== 'object') {
        el[key] = value;
      } else {
        el.setAttribute(key, value === true ? '' : String(value));
      }
    }
    append(el, children);
    return el;
  }

  /** Duck-typed so the same code runs in a browser, a worker, and tests. */
  function isNode(v) {
    return !!v && typeof v === 'object' && typeof v.nodeType === 'number';
  }

  function append(el, children) {
    if (children === undefined || children === null || children === false) return;
    if (Array.isArray(children)) {
      for (var i = 0; i < children.length; i++) append(el, children[i]);
      return;
    }
    if (isNode(children)) { el.appendChild(children); return; }
    el.appendChild(document.createTextNode(String(children)));
  }

  function clear(el) {
    while (el.firstChild) el.removeChild(el.firstChild);
    return el;
  }

  function mount(el, children) {
    clear(el);
    append(el, children);
    return el;
  }

  // ---- Formatters ---------------------------------------------------------

  function pad(n) { return n < 10 ? '0' + n : String(n); }

  function fmtTime(iso) {
    if (!iso) return '—';
    var d = new Date(iso);
    if (isNaN(d.getTime())) return String(iso);
    return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()) +
      ' ' + pad(d.getHours()) + ':' + pad(d.getMinutes());
  }

  function fmtDate(iso) {
    if (!iso) return '—';
    var d = new Date(iso);
    if (isNaN(d.getDate())) return String(iso);
    return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate());
  }

  function fmtNum(n) {
    if (n === null || n === undefined || n === '') return '—';
    return Number(n).toLocaleString('zh-CN');
  }

  function fmtPct(v, digits) {
    if (v === null || v === undefined) return '—';
    return (v * 100).toFixed(digits === undefined ? 0 : digits) + '%';
  }

  function relTime(iso) {
    if (!iso) return '—';
    var t = new Date(iso).getTime();
    if (isNaN(t)) return String(iso);
    var diff = Date.now() - t;
    if (diff < 0) diff = 0;
    var min = Math.floor(diff / 60000);
    if (min < 1) return '刚刚';
    if (min < 60) return min + ' 分钟前';
    var hour = Math.floor(min / 60);
    if (hour < 24) return hour + ' 小时前';
    return Math.floor(hour / 24) + ' 天前';
  }

  /** localStorage-backed store; the demo persists a login between reloads. */
  function store(name) {
    var prefix = 'msfv.' + name + '.';
    return {
      get: function (key, fallback) {
        try {
          var raw = localStorage.getItem(prefix + key);
          return raw === null ? fallback : JSON.parse(raw);
        } catch (e) { return fallback; }
      },
      set: function (key, value) {
        try { localStorage.setItem(prefix + key, JSON.stringify(value)); } catch (e) { /* private mode */ }
      },
      remove: function (key) {
        try { localStorage.removeItem(prefix + key); } catch (e) { /* ignore */ }
      },
      clear: function () {
        try {
          Object.keys(localStorage).forEach(function (k) {
            if (k.indexOf(prefix) === 0) localStorage.removeItem(k);
          });
        } catch (e) { /* ignore */ }
      },
    };
  }

  // ---- Domain labels ------------------------------------------------------

  // 05 §1.6: internal statuses are never displayed; only the four user states.
  var STATE_LABEL = { processing: '处理中', pending: '待处理', done: '已完成', archived: '已归档' };
  var STATE_TONE = { processing: 'info', pending: 'warn', done: 'ok', archived: '' };

  function stateOf(item) {
    if (item.state) return item.state;
    var s = item.status;
    if (s === 'queued' || s === 'verifying' || s === 'retry_wait') return 'processing';
    if (s === 'blocked' || s === 'failed') return 'pending';
    if (s === 'archived') return 'archived';
    return 'done';
  }

  function stateBadge(item) {
    var s = stateOf(item);
    return h('span.badge', { class: STATE_TONE[s] || '' }, STATE_LABEL[s] || s);
  }

  var ADOPTION_LABEL = {
    adopt: '采纳', rewrite: '改写', undetermined: '无法确定', no_need: '无需查证', ambiguous: '语义不明',
  };

  function adoptionBadge(value) {
    if (!value) return h('span.faint', {}, '—');
    var tone = value === 'adopt' ? 'ok' : value === 'rewrite' ? 'info' : value === 'undetermined' ? 'warn' : '';
    return h('span.badge', { class: tone }, ADOPTION_LABEL[value] || value);
  }

  var TASK_STATUS_LABEL = {
    created: '已创建', running: '运行中', paused: '已暂停',
    cancelling: '停止中', cancelled: '已停止', completed: '已完成',
  };

  function taskBadge(status) {
    var tone = status === 'running' ? 'info'
      : status === 'completed' ? 'ok'
      : status === 'paused' || status === 'cancelling' ? 'warn'
      : '';
    return h('span.badge', { class: tone }, TASK_STATUS_LABEL[status] || status);
  }

  var RIGOR_LABEL = { full: '严谨', norm: '标准', lite: '简洁' };

  function rigorLabel(v) { return RIGOR_LABEL[v] || v || '—'; }

  // ---- Evidence rendering (03 §4) ----------------------------------------

  /**
   * One evidence line: prefix (authority + page state) and body (raw_key_text
   * hit). `probe` is optional; without it the row renders its "waiting" state.
   */
  function evidenceRow(evidence, probe, options) {
    var opts = options || {};
    var probeState = probe ? probe.state : 'opening';
    var hits = probe ? probe.hit : null;

    var prefixTone = 'opening';
    var prefixLabel = '待打开';
    var prefixIcon = '○';
    if (probeState === 'ok' || probeState === 'login_required') {
      if (evidence.authority === true) { prefixTone = 'authoritative'; prefixLabel = '权威'; prefixIcon = '◆'; }
      else { prefixTone = 'non-authoritative'; prefixLabel = '非权威'; prefixIcon = '◇'; }
      if (probeState === 'login_required') { prefixTone = 'error'; prefixLabel = '需登录'; prefixIcon = '!'; }
    } else if (probeState === 'download') {
      prefixTone = 'download'; prefixLabel = '下载'; prefixIcon = '↓';
    } else if (probeState === 'error' || probeState === 'error_custom' || probeState === 'redirect_home') {
      prefixTone = 'error';
      prefixLabel = probeState === 'redirect_home' ? '跳首页' : '打不开';
      prefixIcon = '✕';
    }

    var bodyTone = 'na';
    var bodyLabel = '未校验';
    var bodyIcon = '·';
    if (hits) {
      if (hits.result === 'all') { bodyTone = 'all'; bodyLabel = '全部命中'; bodyIcon = '✓'; }
      else if (hits.result === 'partial') { bodyTone = 'partial'; bodyLabel = '部分命中'; bodyIcon = '~'; }
      else if (hits.result === 'none') { bodyTone = 'none'; bodyLabel = '未命中'; bodyIcon = '✕'; }
      else { bodyTone = 'na'; bodyLabel = '无锚点'; bodyIcon = '·'; }
    }

    var rawList = (evidence.raw_key_text || []).filter(function (s) { return String(s).trim() !== ''; });

    var row = h('div.evidence', { dataset: { contentId: evidence.content_id } }, [
      h('span.evidence-prefix', {
        class: 'tone-' + prefixTone,
        title: '可达性 + 权威性（权威性仅作辅助判断）',
      }, [
        h('span.evidence-icon', {}, prefixIcon),
        h('span', {}, prefixLabel),
      ]),
      h('div.evidence-context', {}, [
        h('div.evidence-url', {}, [
          h('a', {
            href: evidence.link, target: '_blank', rel: 'noopener noreferrer',
            onclick: function (e) { e.preventDefault(); opts.onOpen && opts.onOpen(evidence); },
          }, evidence.link),
        ]),
        h('div.evidence-body', { class: 'tone-' + bodyTone }, [
          h('span.evidence-icon', {}, bodyIcon),
          h('span.evidence-hit', {}, bodyLabel),
          rawList.length
            ? h('span.evidence-raw', {}, rawList.map(function (r) {
                return h('code.raw', {}, r);
              }))
            : h('span.faint.small', {}, '无 raw_key_text'),
        ]),
        opts.feedback === false ? null : h('div.evidence-actions', {}, [
          h('button.small.ghost', {
            class: evidence.feedback === 'related' ? 'on' : '',
            onclick: function () { opts.onFeedback && opts.onFeedback(evidence, 'related'); },
          }, evidence.feedback === 'related' ? '✓ 相关' : '标为相关'),
          h('button.small.ghost', {
            class: evidence.feedback === 'unrelated' ? 'on' : '',
            onclick: function () { opts.onFeedback && opts.onFeedback(evidence, 'unrelated'); },
          }, evidence.feedback === 'unrelated' ? '✕ 无关' : '标为无关'),
        ]),
      ]),
    ]);
    return row;
  }

  /** Flatten an illusion into [{section, note, evidence}] for rendering. */
  function evidenceLines(illusion) {
    var out = [];
    if (!illusion || !illusion.content) return out;
    illusion.content.forEach(function (section) {
      var note = section.verification_note || {};
      (note.content || []).forEach(function (ev) {
        out.push({ section: section, note: note, evidence: ev });
      });
    });
    return out;
  }

  // ---- Overlays -----------------------------------------------------------

  function toast(host, message, tone, ms) {
    var el = h('div.toast', { class: tone || '' }, message);
    host.appendChild(el);
    setTimeout(function () {
      el.style.opacity = '0';
      el.style.transition = 'opacity 180ms';
      setTimeout(function () { el.remove(); }, 200);
    }, ms || 3200);
    return el;
  }

  /** Promise-based confirm dialog with an optional typed confirmation. */
  function confirmDialog(options) {
    var opts = options || {};
    return new Promise(function (resolve) {
      var dlg = h('dialog');
      var body = [h('p', {}, opts.message || '确认执行该操作？')];
      var input = null;
      if (opts.requireText) {
        input = h('input', { type: 'text', placeholder: opts.requireText });
        body.push(h('label.field', {}, [h('span', {}, '请输入「' + opts.requireText + '」以确认'), input]));
      }
      dlg.appendChild(h('div.dlg-head', {}, opts.title || '请确认'));
      dlg.appendChild(h('div.dlg-body', {}, body));
      dlg.appendChild(h('div.dlg-foot', {}, [
        h('button', { onclick: function () { dlg.close(); } }, '取消'),
        h('button', {
          class: opts.danger === false ? 'primary' : 'danger',
          onclick: function () {
            if (input && input.value.trim() !== opts.requireText) {
              input.style.borderColor = 'var(--danger)';
              input.focus();
              return;
            }
            dlg.close();
            resolve(true);
          },
        }, opts.okLabel || '确认'),
      ]));
      dlg.addEventListener('close', function () {
        dlg.remove();
        // The confirm button resolves first; this covers Esc / backdrop close.
        resolve(false);
      });
      document.body.appendChild(dlg);
      dlg.showModal();
      setTimeout(function () { (input || dlg.querySelector('button.danger') || dlg).focus(); }, 20);
    });
  }

  // ---- Router -------------------------------------------------------------

  /**
   * Hash router: routes are { '#/tasks': renderFn }. `renderFn(container, ctx)`
   * may return a promise. Unknown routes fall back to `fallback`.
   */
  function router(options) {
    var routes = options.routes || {};
    var outlet = options.outlet;
    var fallback = options.fallback || '#/';
    var current = null;

    function resolve() {
      var hash = location.hash || fallback;
      var path = hash.split('?')[0];
      var query = new URLSearchParams(hash.split('?')[1] || '');
      var handler = routes[path];
      if (!handler) {
        if (path !== fallback) { location.hash = fallback; return; }
        handler = null;
      }
      // Longest-prefix match for detail routes (`#/items/<id>`).
      if (!handler) {
        var keys = Object.keys(routes).sort(function (a, b) { return b.length - a.length; });
        for (var i = 0; i < keys.length; i++) {
          if (keys[i].indexOf(':') < 0) continue;
          var pattern = keys[i].replace(/:[^/]+/g, '([^/]+)');
          var m = new RegExp('^' + pattern + '$').exec(path);
          if (m) {
            handler = routes[keys[i]];
            query.params = m.slice(1);
            break;
          }
        }
      }
      if (!handler) handler = options.notFound;
      if (!handler) return;
      current = path;
      var result = handler(outlet, { path: path, query: query, params: query.params || [] });
      if (options.onNavigate) options.onNavigate(path, query);
      return result;
    }

    window.addEventListener('hashchange', resolve);
    return { resolve: resolve, get current() { return current; } };
  }

  return {
    h: h, append: append, clear: clear, mount: mount,
    fmtTime: fmtTime, fmtDate: fmtDate, fmtNum: fmtNum, fmtPct: fmtPct, relTime: relTime,
    store: store,
    stateOf: stateOf, stateBadge: stateBadge, adoptionBadge: adoptionBadge,
    taskBadge: taskBadge, rigorLabel: rigorLabel,
    STATE_LABEL: STATE_LABEL, ADOPTION_LABEL: ADOPTION_LABEL, TASK_STATUS_LABEL: TASK_STATUS_LABEL,
    evidenceRow: evidenceRow, evidenceLines: evidenceLines,
    toast: toast, confirmDialog: confirmDialog, router: router,
  };
});
