/**
 * In-memory implementation of the REST surface used by the static front-ends.
 *
 * `install()` swaps the page's `fetch` for a router that answers the 06 §2 paths
 * from the demo world. Nothing leaves the page: no network, no LLM, no tools.
 *
 * Response shapes follow `server/testdata/contracts/` where a contract exists.
 * Every path answers in the shape the server returns; the shapes are pinned by
 * server/testdata/contracts/ where a contract exists.
 */
(function (global, factory) {
  if (typeof module === 'object' && module.exports) {
    module.exports = factory(require('./scenario.js'));
  } else {
    global.MSFV = global.MSFV || {};
    global.MSFV.api = factory(global.MSFV.scenario);
  }
})(typeof self !== 'undefined' ? self : this, function (S) {
  'use strict';

  // The UMD parameter is scoped to the wrapper, not the factory, so capture the
  // global object once for the install()/uninstall() pair.
  var G = typeof self !== 'undefined' ? self : globalThis;

  var LATENCY = 120;

  function newWorld() {
    return S.buildWorld();
  }

  function envelope(world, status, body) {
    return {
      ok: status >= 200 && status < 300,
      status: status,
      body: body,
      json: function () { return Promise.resolve(body); },
      text: function () { return Promise.resolve(JSON.stringify(body)); },
      headers: { get: function () { return 'application/json'; } },
    };
  }

  function fail(world, key, extra) {
    var e = S.ERRORS[key];
    var body = { code: e.code, message: e.message, trace_id: traceId(world) };
    var status = e.status;
    if (e.scope) body.scope = e.scope;
    if (extra) Object.assign(body, extra);
    if (key === 'forbidden') status = 403;
    return envelope(world, status, body);
  }

  var traceSeq = 0;
  function traceId(world) {
    traceSeq += 1;
    return 'tr_demo_' + String(traceSeq).padStart(6, '0');
  }

  function bearer(world, headers) {
    var h = headers || {};
    var raw = h.Authorization || h.authorization || '';
    if (!raw) return null;
    var token = raw.replace(/^Bearer\s+/i, '');
    if (token === 'admin') return { kind: 'admin' };
    if (token === 'user') return { kind: 'user' };
    return null;
  }

  function apiKey(world, headers) {
    var h = headers || {};
    var k = h['X-Api-Key'] || h['x-api-key'] || '';
    if (!k) return null;
    if (k.indexOf('ak_live_admin') === 0) return { kind: 'admin' };
    if (k.indexOf('ak_live_') === 0) return { kind: 'user' };
    return null;
  }

  function tokenFor(world, kind) {
    return kind === 'admin' ? 'admin' : 'user';
  }

  function paginate(list, cursor, limit, key) {
    var start = 0;
    if (cursor) {
      for (var i = 0; i < list.length; i++) {
        if (String(list[i][key]) === String(cursor)) { start = i + 1; break; }
      }
    }
    var page = list.slice(start, start + limit);
    return page;
  }

  /**
   * Resolve a task by public id *or* external id.
   *
   * The real server only resolves `tasks.public_id` (`ownedTask` →
   * `TaskByPublicID`), while item DTOs carry the external id in `task_id`
   * (02 §1.5 / `itemView`). So "back to task" from an item cannot work against
   * the server today. The demo accepts both so the pages stay navigable; the
   * mismatch is recorded as an open question rather than papered over.
   */
  function findTask(world, ref) {
    return world.tasks.filter(function (x) {
      return x.task_id === ref || x.external_task_id === ref;
    })[0];
  }

  // ---- Routes -------------------------------------------------------------

  function route(world, method, path, query, headers, body) {
    var m = method.toUpperCase();

    // Public auth (06 §2.1).
    if (m === 'GET' && path === '/auth/signup-policy') {
      return envelope(world, 200, world.signupPolicy);
    }
    if (m === 'POST' && path === '/auth/register') {
      return register(world, body);
    }
    if (m === 'POST' && path === '/auth/login') {
      return login(world, body, false);
    }
    if (m === 'POST' && path === '/auth/refresh') {
      // 06 §2.1: the refresh token travels in the body, not in the Authorization
      // header, and the pair rotates. The demo accepts the demo pair only.
      var rt = String((body && body.refresh_token) || '');
      if (rt === 'rf_admin') return envelope(world, 200, loginBody(world, 'admin'));
      if (rt === 'rf_user' || rt === 'rf_demo_new') return envelope(world, 200, loginBody(world, 'user'));
      return fail(world, 'unauthorized');
    }

    // Account (06 §2.5). `role` is what lets the admin console decide whether to
    // render; the real endpoint returns it since D-2 (2026-11-06).
    if (m === 'GET' && path === '/me') {
      var who = bearer(world, headers);
      if (!who) return fail(world, 'unauthorized');
      if (who.kind === 'admin') {
        return envelope(world, 200, {
          user_id: world.admin.user_id, email: world.admin.email,
          authority: world.admin.authority, registered_via: 'invite',
          rigors: world.admin.rigors, role: 'admin',
          preferences: world.user.preferences,
        });
      }
      return envelope(world, 200, {
        user_id: world.user.user_id, email: world.user.email,
        authority: world.user.authority, registered_via: world.user.registered_via,
        rigors: world.user.rigors, role: 'user', credits: world.user.balance,
        preferences: world.user.preferences,
      });
    }
    // Per-user preferences (D-1).
    if (m === 'PATCH' && path === '/me/preferences') {
      Object.assign(world.user.preferences, body || {});
      return envelope(world, 200, world.user.preferences);
    }
    if (m === 'POST' && path === '/me/invite-upgrade') {
      if (world.user.authority === 'cobuilder') return fail(world, 'conflict', { message: '账号已是高等级，无需升级' });
      if (!body || body.invite_code !== 'INV-DEMO') return fail(world, 'invite');
      world.user.authority = 'cobuilder';
      world.user.rigors = S.RIGORS.cobuilder.slice();
      return envelope(world, 200, { authority: 'cobuilder', rigors: world.user.rigors });
    }

    // Keys (06 §2.2).
    if (m === 'GET' && path === '/keys') {
      if (!bearer(world, headers)) return fail(world, 'unauthorized');
      return envelope(world, 200, { keys: world.keys });
    }
    if (m === 'POST' && path === '/keys') {
      if (!bearer(world, headers)) return fail(world, 'unauthorized');
      var note = (body && body.note) || '';
      var suffix = String(world.keys.length + 1).padStart(4, '0');
      var created = {
        id: 'k_DEMO9' + suffix,
        key: 'ak_live_demo_' + suffix + '_only_shown_once',
        key_prefix: 'ak_live_demo…',
        note: note,
        status: 'active',
        created_at: world.now,
        last_used_at: null,
      };
      world.keys.unshift({
        id: created.id, key_prefix: created.key_prefix, note: note,
        status: 'active', created_at: created.created_at, last_used_at: null,
      });
      world.lastCreatedKey = created;
      return envelope(world, 201, created);
    }
    var keyMatch = /^\/keys\/([^/]+)$/.exec(path);
    if (keyMatch && m === 'PATCH') {
      // Q12 / D-3: PATCH disables (frequent, reversible).
      if (!bearer(world, headers)) return fail(world, 'unauthorized');
      if (!body || body.status !== 'disabled') {
        return fail(world, 'validation', { message: 'status 只接受 disabled' });
      }
      for (var i = 0; i < world.keys.length; i++) {
        if (world.keys[i].id === keyMatch[1]) {
          world.keys[i].status = 'disabled';
          return envelope(world, 200, { id: keyMatch[1], status: 'disabled' });
        }
      }
      return fail(world, 'not_found');
    }
    if (keyMatch && m === 'DELETE') {
      // Q12 / D-3: DELETE removes the key permanently. The old `?purge=1`
      // spelling is gone — it was the pre-decision shape.
      if (!bearer(world, headers)) return fail(world, 'unauthorized');
      var before = world.keys.length;
      world.keys = world.keys.filter(function (k) { return k.id !== keyMatch[1]; });
      if (world.keys.length === before) return fail(world, 'not_found');
      return envelope(world, 200, { id: keyMatch[1], deleted: true });
    }

    // Credits (06 §2.2).
    if (m === 'GET' && path === '/credits/balance') {
      if (!apiKey(world, headers) && !bearer(world, headers)) return fail(world, 'unauthorized');
      var bal = world.user.balance;
      var th = world.user.thresholds;
      var level = bal < th.critical_estimated ? 'critical' : (bal < th.warn ? 'warn' : 'none');
      var price = Math.max(th.critical_estimated, 1);
      return envelope(world, 200, {
        balance: bal,
        low_level: level,
        estimated_remaining_items: Math.floor(bal / price),
        thresholds: { warn: th.warn, critical_estimated: th.critical_estimated },
      });
    }
    if (m === 'GET' && path === '/credits/ledger') {
      if (!bearer(world, headers)) return fail(world, 'unauthorized');
      var type = query.get('type') || '';
      // GAP D-4: from/to are documented in 06 §2.2 but the server only reads type.
      var from = query.get('from') || '';
      var to = query.get('to') || '';
      var rows = world.ledger.filter(function (e) {
        if (type && e.type !== type) return false;
        if (from && e.created_at.slice(0, 10) < from) return false;
        if (to && e.created_at.slice(0, 10) > to) return false;
        return true;
      });
      var limit = parseInt(query.get('limit') || '50', 10);
      var cursor = query.get('cursor');
      var page = paginate(rows, cursor, limit, 'id');
      var last = page.length ? page[page.length - 1].id : null;
      return envelope(world, 200, {
        entries: page,
        next_cursor: rows.length > page.length && last !== null ? last : null,
      });
    }
    if (m === 'POST' && path === '/credits/recharge') {
      if (!bearer(world, headers)) return fail(world, 'unauthorized');
      return fail(world, 'payment');
    }

    // Tasks (06 §2.3).
    if (m === 'POST' && path === '/tasks') {
      if (!apiKey(world, headers) && !bearer(world, headers)) return fail(world, 'unauthorized');
      var ext = (body && body.external_task_id) || '';
      var existing = world.tasks.filter(function (t) { return t.external_task_id === ext; })[0];
      if (existing) {
        return envelope(world, 200, {
          task_id: existing.task_id, external_task_id: existing.external_task_id,
          source: existing.source, status: existing.status, rigor: existing.rigor, created: false,
        });
      }
      var t = {
        task_id: 't_DEMO' + String(Date.now()).slice(-6),
        external_task_id: ext,
        source: (body && body.source) || 'page',
        status: 'running',
        rigor: (body && body.rigor) || 'full',
        total_items: 0, progress: 0,
        counts: { total: 0, queued: 0, verifying: 0, ready: 0, blocked: 0, failed: 0, submitted: 0, archived: 0 },
        created_at: world.now, updated_at: world.now,
      };
      world.tasks.unshift(t);
      return envelope(world, 200, {
        task_id: t.task_id, external_task_id: t.external_task_id, source: t.source,
        status: t.status, rigor: t.rigor, created: true,
      });
    }
    if (m === 'GET' && path === '/tasks') {
      if (!apiKey(world, headers) && !bearer(world, headers)) return fail(world, 'unauthorized');
      var tLimit = parseInt(query.get('limit') || '50', 10);
      var tCursor = query.get('cursor');
      var tPage = paginate(world.tasks, tCursor, tLimit, 'task_id');
      var tLast = tPage.length ? tPage[tPage.length - 1].task_id : null;
      // `GET /tasks` returns the summary fields only; progress/counts come from
      // `GET /tasks/{id}` (06 §2.3).
      return envelope(world, 200, {
        tasks: tPage.map(function (x) {
          return {
            task_id: x.task_id, external_task_id: x.external_task_id, source: x.source,
            status: x.status, rigor: x.rigor, total_items: x.total_items,
            created_at: x.created_at, updated_at: x.updated_at,
          };
        }),
        next_cursor: world.tasks.length > tPage.length && tLast ? tLast : null,
      });
    }
    var taskMatch = /^\/tasks\/([^/]+)$/.exec(path);
    if (taskMatch && m === 'GET') {
      var found = findTask(world, taskMatch[1]);
      if (!found) return fail(world, 'not_found');
      return envelope(world, 200, found);
    }
    var statsMatch = /^\/tasks\/([^/]+)\/stats$/.exec(path);
    if (statsMatch && m === 'GET') {
      var st = findTask(world, statsMatch[1]);
      if (!st) return fail(world, 'not_found');
      var mine = world.items.filter(function (x) { return x.task_id === st.external_task_id; });
      // 03 §1 Q4: submitted_today is counted per task per day, never accumulated
      // on the client. The world is a single demo day, so submitted_today is
      // "items of this task in `submitted`".
      var doneCount = mine.filter(function (x) { return x.status === 'submitted'; }).length;
      return envelope(world, 200, {
        task_id: st.task_id,
        date: query.get('date') || world.now.slice(0, 10),
        submitted_today: doneCount,
        completed_today: doneCount,
        total_items: st.total_items || mine.length,
      });
    }
    var itemsMatch = /^\/tasks\/([^/]+)\/items$/.exec(path);
    if (itemsMatch && m === 'GET') {
      var it = findTask(world, itemsMatch[1]);
      if (!it) return fail(world, 'not_found');
      var list = world.items.filter(function (x) { return x.task_id === it.external_task_id; });
      var want = query.get('status') || '';
      var wantState = query.get('state') || '';
      if (want) {
        list = list.filter(function (x) { return x.status === want; });
      }
      if (wantState) {
        // 05 §1.6: the UI filters by user state, which spans several internal
        // statuses — a single `status` value cannot express that (Q9).
        list = list.filter(function (x) { return x.state === wantState; });
      }
      var iLimit = parseInt(query.get('limit') || '50', 10);
      var iCursor = query.get('cursor');
      var iPage = paginate(list, iCursor, iLimit, 'item_id');
      var iLast = iPage.length ? iPage[iPage.length - 1].item_id : null;
      return envelope(world, 200, {
        items: iPage.map(toUserItem),
        next_cursor: list.length > iPage.length && iLast ? iLast : null,
      });
    }
    var exportMatch = /^\/tasks\/([^/]+)\/export-data$/.exec(path);
    if (exportMatch && m === 'GET') {
      if (!apiKey(world, headers) && !bearer(world, headers)) return fail(world, 'unauthorized');
      return envelope(world, 200, {
        task_id: world.exportMeta.task_id,
        total: world.exportMeta.total,
        seq_ok: world.exportMeta.seq_ok,
        rows: world.exportRows,
        next_cursor: null,
      });
    }
    if (m === 'POST' && path === '/upload/xlsx') {
      if (!bearer(world, headers) && !apiKey(world, headers)) return fail(world, 'unauthorized');
      var uploaded = (body && body.rows) || [];
      var accepted = 0;
      var rejected = [];
      for (var r = 0; r < uploaded.length; r++) {
        var row = uploaded[r];
        if (!row || !row.fact_id) {
          rejected.push({ row_seq: row ? row.row_seq : r + 1, reason: 'E_VALIDATION', field: 'fact_id' });
          continue;
        }
        accepted += 1;
        var seq = row.row_seq;
        world.items.push({
          item_id: 'it_u_DEMO0001_208272_' + row.fact_id,
          task_id: '208272', fact_id: row.fact_id, status: 'queued',
          adoption_status: '', rewritten_claim: '', illusion: null, explanation: '',
          evidence_links: [], version: 1, claim_text: row.claim || '',
          row_seq: seq, state: 'processing',
        });
      }
      return envelope(world, 202, {
        task_id: (body && body.query_id) || '208272',
        internal_task_id: 't_DEMO208272',
        accepted_rows: accepted,
        skipped_rows: uploaded.filter(function (x) { return x && x.claim === ''; }).length,
        rejected_rows: rejected.length ? rejected : null,
      });
    }

    // Items (06 §2.3).
    var itemMatch = /^\/items\/([^/]+)$/.exec(path);
    if (itemMatch) {
      var target = world.itemDetail[itemMatch[1]];
      if (!target) return fail(world, 'not_found');
      if (m === 'GET') return envelope(world, 200, toUserItem(target));
      if (m === 'PATCH') {
        var patch = body || {};
        if (patch.adoption_status !== undefined) {
          var okEnum = S.ADOPTION.some(function (a) { return a.value === patch.adoption_status; });
          if (!okEnum) return fail(world, 'validation', { message: 'adoption_status 取值不合法' });
          target.adoption_status = patch.adoption_status;
        }
        if (patch.adoption_status === 'rewrite' && !String(patch.rewritten_claim || '').trim()) {
          return fail(world, 'validation', { message: '改写结论必须填写改写后的陈述' });
        }
        if (patch.rewritten_claim !== undefined) target.rewritten_claim = patch.rewritten_claim;
        if (patch.explanation !== undefined) target.explanation = patch.explanation;
        if (patch.evidence_links !== undefined) {
          var wanted = patch.evidence_links || [];
          var kept = [];
          for (var w = 0; w < wanted.length; w++) {
            var url = String(wanted[w] || '').trim();
            if (!url) continue;
            var before = (target.evidence_links || []).filter(function (l) { return l.url === url; })[0];
            kept.push(before || { url: url, raw_key_text: [], authority: false });
          }
          target.evidence_links = kept;
        }
        target.version += 1;
        world.audit.unshift({
          id: world.audit[0].id + 1, actor_type: 'user', actor_id: world.user.user_id,
          action: 'item_edit', target: target.item_id, detail_json: JSON.stringify(patch),
          created_at: world.now,
        });
        return envelope(world, 200, toUserItem(target));
      }
      if (m === 'DELETE') {
        // 02 §2.3: deleting the current version removes it and restores the
        // newest surviving history version as the new current one. The demo
        // world keeps a flat list, so it models the common case where there is
        // no history: the item simply disappears.
        delete world.itemDetail[itemMatch[1]];
        world.items = (world.items || []).filter(function (x) { return x.item_id !== itemMatch[1]; });
        return envelope(world, 200, { item_id: target.item_id, deleted: true, status: 'deleted' });
      }
    }
    var retryMatch = /^\/items\/([^/]+)\/retry$/.exec(path);
    if (retryMatch && m === 'POST') {
      var rit = world.itemDetail[retryMatch[1]];
      if (!rit) return fail(world, 'not_found');
      if (world.forceError === 'retry_user') return fail(world, 'retry_user');
      if (world.forceError === 'retry_item') return fail(world, 'retry_item');
      if (rit.status === 'archived') return fail(world, 'validation', { message: '已归档条目不可重试' });
      rit.status = 'queued';
      rit.state = 'processing';
      rit.last_error_code = '';
      return envelope(world, 200, toUserItem(rit));
    }
    var recheckMatch = /^\/items\/([^/]+)\/recheck$/.exec(path);
    if (recheckMatch && m === 'POST') {
      var oit = world.itemDetail[recheckMatch[1]];
      if (!oit) return fail(world, 'not_found');
      if (world.user.balance < world.user.thresholds.critical_estimated) return fail(world, 'quota');
      oit.status = 'archived';
      oit.state = 'archived';
      var attempt = 2;
      var nextId = oit.item_id + '_a' + attempt;
      var copy = Object.assign({}, oit, {
        item_id: nextId, status: 'queued', state: 'processing',
        adoption_status: '', rewritten_claim: '', explanation: '', illusion: null,
        evidence_links: [], version: 1,
      });
      world.itemDetail[nextId] = copy;
      world.items.push(copy);
      world.user.balance -= world.user.thresholds.critical_estimated;
      return envelope(world, 202, { item_id: nextId, fact_id: oit.fact_id, attempt: attempt, status: 'queued' });
    }

    // Feedback (06 §2.4).
    if (m === 'POST' && path === '/feedback') {
      if (!apiKey(world, headers) && !bearer(world, headers)) return fail(world, 'unauthorized');
      var results = [];
      var entries = (body && body.items) || [];
      for (var f = 0; f < entries.length; f++) {
        var fb = entries[f];
        var hit = world.itemDetail[fb.item_id];
        var done = false;
        if (hit && hit.illusion) {
          for (var s = 0; s < hit.illusion.content.length; s++) {
            var note = hit.illusion.content[s].verification_note;
            for (var c = 0; c < note.content.length; c++) {
              if (note.content[c].content_id === fb.content_id) {
                note.content[c].feedback = fb.feedback;
                done = true;
              }
            }
          }
          if (done) {
            hit.evidence_links = (hit.evidence_links || []).filter(function (l) {
              return !(l.url && hit.illusion.content.some(function (sec) {
                return sec.verification_note.content.some(function (ev) {
                  return ev.link === l.url && ev.feedback === 'unrelated';
                });
              }));
            });
            hit.version += 1;
          }
        }
        results.push({ item_id: fb.item_id, content_id: fb.content_id, ok: done });
      }
      return envelope(world, 200, { results: results });
    }

    // Admin routes (ADR-039).
    if (path.indexOf('/admin/v1/') === 0 || path.indexOf('/admin/') === 0) {
      var adminAuth = bearer(world, headers);
      var adminKey = apiKey(world, headers);
      var isAdmin = (adminAuth && adminAuth.kind === 'admin') || (adminKey && adminKey.kind === 'admin');
      if (!adminAuth && !adminKey) return fail(world, 'unauthorized');
      if (!isAdmin) return fail(world, 'forbidden');
      return adminRoute(world, m, path, query, body);
    }

    return envelope(world, 404, {
      code: 'E_NOT_FOUND', message: '演示环境未实现该接口：' + m + ' ' + path,
      trace_id: traceId(world),
    });
  }

  function adminRoute(world, m, path, query, body) {
    if (path === '/admin/v1/stats') return envelope(world, 200, world.adminStats);
    var aItem = /^\/admin\/v1\/items\/([^/]+)$/.exec(path);
    if (aItem && m === 'GET') {
      var userItem = world.itemDetail[aItem[1]];
      if (!userItem) return fail(world, 'not_found');
      var adminView = Object.assign({}, toUserItem(userItem), {
        // 05 §2.9: admin sees what the user DTO strips. `argument` here is the
        // raw explanation source (02 §1.5) — the only field the demo has for it.
        argument: userItem.explanation,
        claim_text: userItem.claim_text,
        provider: 'opencode',
        prompt_version: world.promptVersions[0].version,
        rigor: 'full',
        attempt: 1,
        row_seq: userItem.row_seq,
        workflow: 'pending',
        search_calls: 2,
        fetch_calls: 1,
        tokens_total: 13194,
        budget_exhausted: false,
        retry_count: 0,
        manual_retry_count: 0,
        last_error_code: userItem.last_error_code || '',
        created_at: world.now,
        // Tool spend for this item (migration 0004). Priced from the same rate
        // the usage page shows, so the two views cannot disagree.
        tool_calls: world.toolCalls.filter(function (c) { return c.item_id === userItem.item_id; }),
        tool_cost: (function () {
          var mine = world.toolCalls.filter(function (c) { return c.item_id === userItem.item_id; });
          var s = mine.filter(function (c) { return c.kind === 'search'; }).length;
          var f = mine.filter(function (c) { return c.kind === 'fetch'; }).length;
          var toolMu = Math.round((s * world.toolRate.search + f * world.toolRate.fetch) * 1e6);
          var modelMu = Math.round(toolMu * 0.98);
          return {
            search_calls: s, fetch_calls: f,
            tool_cost_micros: toolMu, model_cost_micros: modelMu,
            total_cost_micros: toolMu + modelMu,
            tokens_in: 18450, tokens_out: 1180, provider: 'opencode',
            created_at: world.now, has_cost_detail: true,
          };
        })(),
        detail: { user_id: 1, internal_id: 100 + (userItem.row_seq || 0), manual_edit: userItem.version > 1, illusion_raw: userItem.illusion },
      });
      return envelope(world, 200, adminView);
    }
    var aUser = /^\/admin\/v1\/users\/([^/]+)$/.exec(path);
    if (aUser && m === 'GET') {
      var au = world.adminUsers.filter(function (u) { return u.user_id === aUser[1]; })[0];
      if (!au) return fail(world, 'not_found');
      return envelope(world, 200, Object.assign({ detail: { internal_id: 1 } }, au));
    }
    // GAP D-5.
    if (path === '/admin/v1/users' && m === 'GET') {
      var q = (query.get('q') || '').toLowerCase();
      var state = query.get('status') || '';
      var users = world.adminUsers.filter(function (u) {
        if (q && u.email.toLowerCase().indexOf(q) < 0 && u.user_id.toLowerCase().indexOf(q) < 0) return false;
        if (state && u.status !== state) return false;
        return true;
      });
      return envelope(world, 200, { users: users, next_cursor: null });
    }
    // GAP D-6.
    if (path === '/admin/v1/items' && m === 'GET') {
      var fq = (query.get('q') || '').toLowerCase();
      var st = query.get('status') || '';
      var stateKey = query.get('state') || '';
      var rows = world.items.filter(function (x) {
        if (fq && x.fact_id.toLowerCase().indexOf(fq) < 0 && x.item_id.toLowerCase().indexOf(fq) < 0) return false;
        if (st && x.status !== st) return false;
        if (stateKey && x.state !== stateKey) return false;
        return true;
      }).map(function (x) {
        return {
          item_id: x.item_id, task_id: x.task_id, fact_id: x.fact_id,
          status: x.status, state: x.state, adoption_status: x.adoption_status,
          claim_text: x.claim_text, version: x.version, created_at: world.now,
        };
      });
      return envelope(world, 200, { items: rows, next_cursor: null });
    }
    // Implemented server-side (migration 0004): tool invocations and their cost.
    if (path === '/admin/v1/tool-calls' && m === 'GET') {
      var itemFilter = query.get('item_id') || '';
      var kindFilter = query.get('kind') || '';
      if (kindFilter && kindFilter !== 'search' && kindFilter !== 'fetch') {
        return fail(world, 'validation', { message: 'kind 只能是 search 或 fetch' });
      }
      var limit = parseInt(query.get('limit') || '100', 10);
      var list = world.toolCalls.filter(function (c) {
        if (itemFilter && c.item_id !== itemFilter) return false;
        if (kindFilter && c.kind !== kindFilter) return false;
        return true;
      }).slice(0, limit);
      return envelope(world, 200, { calls: list, next_cursor: null });
    }
    if (path === '/admin/v1/tool-usage' && m === 'GET') {
      var since = query.get('since') || '2026-10-23T09:00:00Z';
      var usageCalls = world.toolCalls;
      var searches = usageCalls.filter(function (c) { return c.kind === 'search'; }).length;
      var fetches = usageCalls.filter(function (c) { return c.kind === 'fetch'; }).length;
      var hits = usageCalls.filter(function (c) { return c.from_cache; }).length;
      var failures = usageCalls.filter(function (c) { return c.error_code; }).length;
      var chars = usageCalls.reduce(function (a, c) { return a + c.chars_out; }, 0);
      var rate = world.toolRate;
      var toolMicros = Math.round((searches * rate.search + fetches * rate.fetch) * 1e6);
      // Model spend for the same window. DEMO: priced so the split matches the
      // measured 20-row lite run (manual/replay-report.md §14: tool and model
      // spend land within a few percent of each other), which is the story the
      // page exists to tell.
      var modelMicros = Math.round(toolMicros * 0.98);
      var domainMap = {};
      usageCalls.forEach(function (c) {
        if (c.kind !== 'fetch' || !c.domain) return;
        if (!domainMap[c.domain]) domainMap[c.domain] = { domain: c.domain, calls: 0, cache_hits: 0 };
        domainMap[c.domain].calls += 1;
        if (c.from_cache) domainMap[c.domain].cache_hits += 1;
      });
      var topDomains = Object.keys(domainMap).map(function (k) { return domainMap[k]; })
        .sort(function (a, b) { return b.calls - a.calls; });
      return envelope(world, 200, {
        since: since,
        window: 'custom',
        totals: {
          searches: searches, fetches: fetches, cache_hits: hits,
          cache_hit_rate: usageCalls.length ? hits / usageCalls.length : 0,
          failures: failures, chars_out: chars,
        },
        cost: {
          tool_micros: toolMicros, model_micros: modelMicros,
          total_micros: toolMicros + modelMicros, currency: 'CNY',
        },
        rates: { search_per_call: rate.search, fetch_per_call: rate.fetch },
        top_domains: topDomains,
        per_day: world.toolPerDay,
      });
    }
    // GAP D-7.
    if (path === '/admin/v1/audit' && m === 'GET') {
      var actor = query.get('actor') || '';
      var action = query.get('action') || '';
      var logs = world.audit.filter(function (a) {
        if (actor && a.actor_id !== actor) return false;
        if (action && a.action !== action) return false;
        return true;
      });
      return envelope(world, 200, { entries: logs, next_cursor: null, actions: ['item_edit', 'invite_upgrade', 'credit_grant', 'register'] });
    }
    // GAP D-8.
    if (path === '/admin/v1/billing' && m === 'GET') {
      return envelope(world, 200, {
        balance_buckets: [
          { label: '0', count: 2 }, { label: '1–49', count: 11 },
          { label: '50–199', count: 19 }, { label: '200+', count: 5 },
        ],
        today: { consumed: 214, granted: 30, refunded: 5, failed_unbilled: 7 },
        window_30d: { consumed: 4820, items: 964 },
      });
    }
    // GAP D-9.
    if (path === '/admin/v1/providers' && m === 'GET') {
      return envelope(world, 200, {
        groups: [
          { provider: 'opencode', model: 'claude-sonnet-4-5', prompt_version: 'pv_20261022_3', calls: 1860, failures: 41, success_rate: 0.978, tokens: 1849200, p50_latency_ms: 18400 },
          { provider: 'deepseek', model: 'deepseek-chat', prompt_version: 'pv_20261022_3', calls: 122, failures: 9, success_rate: 0.926, tokens: 118400, p50_latency_ms: 12600 },
        ],
      });
    }
    // GAP D-10.
    if (path === '/admin/v1/quota' && m === 'GET') {
      return envelope(world, 200, { snapshots: world.quota, tightest: 'monthly' });
    }
    // GAP D-11.
    if (path === '/admin/v1/prompts' && m === 'GET') {
      return envelope(world, 200, {
        blocks: world.promptBlocks,
        versions: world.promptVersions,
        assemblies: {
          full: '【角色与总则】…【采纳判定规则】…【证据与权威性】…【原文锚点规则】…【输出模板】…【示例】…【收尾约束】',
          norm: '【角色与总则】…【采纳判定规则】…【证据与权威性】…【输出模板】…【示例】…【收尾约束】',
          lite: '【角色与总则】…【采纳判定规则】…【输出模板】…【lite 档差异】…【收尾约束】',
        },
      });
    }
    // GAP D-12.
    if (path === '/admin/v1/credits/grant' && m === 'POST') {
      var target = world.adminUsers.filter(function (u) { return u.user_id === (body && body.user_id); })[0];
      if (!target) return fail(world, 'not_found');
      var delta = parseInt((body && body.delta) || 0, 10);
      if (!delta) return fail(world, 'validation', { message: '数量必填' });
      target.credit_balance += delta;
      world.audit.unshift({
        id: world.audit[0].id + 1, actor_type: 'admin', actor_id: world.admin.user_id,
        action: 'credit_grant', target: target.user_id,
        detail_json: JSON.stringify({ delta: delta, reason: (body && body.reason) || '' }),
        created_at: world.now,
      });
      return envelope(world, 200, { user_id: target.user_id, credit_balance: target.credit_balance });
    }
    // GAP D-13.
    var roleMatch = /^\/admin\/v1\/users\/([^/]+)\/role$/.exec(path);
    if (roleMatch && m === 'PATCH') {
      var ru = world.adminUsers.filter(function (u) { return u.user_id === roleMatch[1]; })[0];
      if (!ru) return fail(world, 'not_found');
      if (body && body.role !== 'admin' && body.role !== 'user') return fail(world, 'validation', { message: 'role 取值不合法' });
      ru.role = body.role;
      world.audit.unshift({
        id: world.audit[0].id + 1, actor_type: 'admin', actor_id: world.admin.user_id,
        action: 'role_change', target: ru.user_id, detail_json: JSON.stringify(body), created_at: world.now,
      });
      return envelope(world, 200, { user_id: ru.user_id, role: ru.role });
    }
    return envelope(world, 404, { code: 'E_NOT_FOUND', message: '演示环境未实现该接口：' + path, trace_id: traceId(world) });
  }

  // 02 §1.3: the user projection never carries argument/provider/prompt_version.
  function toUserItem(it) {
    return {
      item_id: it.item_id,
      task_id: it.task_id,
      fact_id: it.fact_id,
      claim_text: it.claim_text,
      status: it.status,
      adoption_status: it.adoption_status,
      rewritten_claim: it.rewritten_claim,
      illusion: it.illusion,
      explanation: it.explanation,
      evidence_links: it.evidence_links,
      version: it.version,
      // DEMO-only fields the static UI needs and the server does not return yet.
      state: it.state,
      row_seq: it.row_seq,
      last_error_code: it.last_error_code || '',
    };
  }

  function register(world, body) {
    var email = String((body && body.email) || '').toLowerCase().trim();
    var password = String((body && body.password) || '');
    var code = String((body && body.invite_code) || '').trim();
    if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email)) return fail(world, 'validation', { message: '邮箱格式不正确' });
    if (password.length < 8) return fail(world, 'validation', { message: '密码长度需为 8–128 个字符' });
    if (world.signupPolicy.require_invite_code && !code) return fail(world, 'invite');
    if (code && code !== 'INV-DEMO') return fail(world, 'invite');
    var authority = code ? 'cobuilder' : 'basic';
    var via = code ? 'invite' : 'public';
    return envelope(world, 201, {
      user_id: 'u_DEMO_NEW', email: email, authority: authority, registered_via: via,
      rigors: S.RIGORS[authority].slice(),
      access_token: tokenFor(world, authority === 'cobuilder' ? 'user' : 'user'),
      refresh_token: 'rf_demo_new', expires_in: 900,
    });
  }

  function loginBody(world, kind) {
    if (kind === 'admin') {
      return {
        user_id: world.admin.user_id, authority: world.admin.authority,
        rigors: world.admin.rigors, access_token: 'admin', refresh_token: 'rf_admin', expires_in: 900,
      };
    }
    return {
      user_id: world.user.user_id, authority: world.user.authority,
      rigors: world.user.rigors, access_token: 'user', refresh_token: 'rf_user', expires_in: 900,
    };
  }

  function login(world, body, isAdmin) {
    var email = String((body && body.email) || '').toLowerCase().trim();
    var password = String((body && body.password) || '');
    if (email === world.admin.email && password === world.admin.password) {
      return envelope(world, 200, loginBody(world, 'admin'));
    }
    if (email === world.user.email && password === world.user.password) {
      return envelope(world, 200, loginBody(world, 'user'));
    }
    // 06 §2.1: never say which field was wrong.
    return fail(world, 'unauthorized');
  }

  // ---- fetch shim ---------------------------------------------------------

  function install(options) {
    var opts = options || {};
    var world = opts.world || newWorld();
    var latency = opts.latency === undefined ? LATENCY : opts.latency;
    var log = opts.log || function () {};
    var base = opts.baseUrl || '/api/v1';

    var impl = function (input, init) {
      var url = typeof input === 'string' ? input : String(input && input.url);
      var method = (init && init.method) || 'GET';
      var headers = (init && init.headers) || {};
      var body = null;
      if (init && typeof init.body === 'string' && init.body) {
        try { body = JSON.parse(init.body); } catch (e) { body = init.body; }
      }
      var parsed = new URL(url, 'http://demo.local');
      var path = parsed.pathname;
      if (path.indexOf(base) === 0) path = path.slice(base.length);
      if (path.indexOf('/api/v1') === 0) path = path.slice('/api/v1'.length);
      var res = route(world, method, path, parsed.searchParams, headers, body);
      log(method + ' ' + parsed.pathname + ' → ' + res.status);
      return new Promise(function (resolve) {
        setTimeout(function () {
          resolve({
            ok: res.ok,
            status: res.status,
            headers: res.headers,
            json: res.json,
            text: res.text,
          });
        }, latency);
      });
    };

    var original = G.fetch;
    G.fetch = impl;
    var handle = {
      world: world,
      latency: latency,
      baseUrl: base,
      /**
       * Direct router access for `web/shared/api/client.js` (H-1). The installed
       * `fetch` stays for code that calls fetch itself; the shared client uses
       * this so switching to live mode is observable in one place.
       */
      route: function (method, path, query, headers, body) {
        var p = String(path || '');
        if (p.indexOf(base) === 0) p = p.slice(base.length);
        if (p.indexOf('/api/v1') === 0) p = p.slice('/api/v1'.length);
        return route(world, method, p, query || new URLSearchParams(''), headers || {}, body);
      },
      reset: function () { world = newWorld(); this.world = world; return world; },
      uninstall: function () { G.fetch = original; },
      /** Force one specific error on the next retry call (demo affordance). */
      forceError: function (key) { world.forceError = key; },
      clearForceError: function () { world.forceError = null; },
      log: log,
    };
    if (G.MSFV && G.MSFV.client) G.MSFV.client.registerMock(handle);
    return handle;
  }

  return {
    install: install,
    route: route,
    newWorld: newWorld,
    toUserItem: toUserItem,
    ERRORS: S.ERRORS,
  };
});
