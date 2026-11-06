/**
 * In-memory WebSocket client that speaks the 06 §3 protocol to a scripted
 * server. The sidepanel uses the same code path as production (`onopen`,
 * `send`, `onmessage`, `close`), so swapping in a real socket is a one-line
 * change in `app.js`.
 *
 * Event semantics implemented here: hello/hello_ack (with `last_event_id`
 * replay), claim.submit → item.created/updated, item.result, task.state,
 * task.done, error, ping/pong, and `replay_truncated`.
 */
(function (global, factory) {
  if (typeof module === 'object' && module.exports) {
    module.exports = factory(require('./scenario.js'));
  } else {
    global.MSFV = global.MSFV || {};
    global.MSFV.ws = factory(global.MSFV.scenario);
  }
})(typeof self !== 'undefined' ? self : this, function (S) {
  'use strict';

  var BACKOFF_MS = [1000, 2000, 4000, 8000, 16000, 30000];

  function MockWebSocket(world, options) {
    var self = this;
    var opts = options || {};
    this.world = world;
    this.readyState = 0; // CONNECTING
    this.onopen = null;
    this.onmessage = null;
    this.onclose = null;
    this.onerror = null;
    this.eventId = 0;
    this.lastSeen = null;
    this.helloAck = null;
    this.sent = [];
    this.closedByUser = false;
    this.heartbeatOk = true;
    this._timers = [];
    this._script = opts.script || null;

    this._later(function () {
      if (self.readyState !== 0) return;
      self.readyState = 1; // OPEN
      if (self.onopen) self.onopen({});
    }, 150);
  }

  MockWebSocket.prototype._later = function (fn, ms) {
    var id = setTimeout(fn, ms);
    this._timers.push(id);
    return id;
  };

  MockWebSocket.prototype._emit = function (type, payload, eventId) {
    if (this.readyState !== 1) return;
    var frame = { v: 1, type: type, ts: this.world.now };
    if (eventId !== undefined && eventId !== null) frame.event_id = eventId;
    if (payload !== undefined) frame.payload = payload;
    this.sent.push(frame);
    if (this.onmessage) this.onmessage({ data: JSON.stringify(frame) });
  };

  MockWebSocket.prototype._nextEvent = function () {
    this.eventId += 1;
    return this.eventId;
  };

  MockWebSocket.prototype.send = function (raw) {
    var self = this;
    var frame;
    try { frame = JSON.parse(raw); } catch (e) { return; }
    if (frame.type === 'ping') {
      this._later(function () {
        self._emit('pong', { ts: self.world.now });
      }, 20);
      return;
    }
    if (frame.type === 'hello') {
      this._later(function () { self._hello(frame.payload || {}); }, 80);
      return;
    }
    if (frame.type === 'claim.submit') {
      this._later(function () { self._claim(frame.payload || {}); }, 200);
      return;
    }
    if (frame.type === 'task.stop') {
      var taskId = (frame.payload || {}).task_id;
      var task = this.world.tasks.filter(function (t) { return t.task_id === taskId; })[0];
      if (task) {
        // 03 §7.1 / D9: stop only halts scheduling; in-flight items finish.
        task.status = 'cancelling';
        this._emit('task.state', {
          task_id: task.task_id, status: task.status, progress: task.progress, counts: task.counts,
        }, this._nextEvent());
      }
      return;
    }
    if (frame.type === 'item.review') {
      this._later(function () { self._review(frame.payload || {}); }, 120);
      return;
    }
    if (frame.type === 'feedback.submit') {
      // Handled by the REST endpoint in the UI; ack silently here.
      return;
    }
    this._emit('error', { code: 'E_VALIDATION', message: '未知消息类型' }, this._nextEvent());
  };

  MockWebSocket.prototype._hello = function (p) {
    var key = String(p.app_key || '');
    if (key.indexOf('ak_live_') !== 0) {
      this._emit('error', { code: 'E_KEY_INVALID', message: S.ERRORS.key_invalid.message });
      this.close(4001, 'invalid key');
      return;
    }
    var lastEventId = p.last_event_id || 0;
    // 06 §3.2: the replay window holds the last 1000 events; the demo keeps a
    // single stored frame so the truncated path stays reachable.
    var truncated = lastEventId > 0 && lastEventId < Math.max(1, this.world.storedEventId - 1000);
    this.helloAck = {
      session_id: 's_demo_1',
      user_id: this.world.user.user_id,
      authority: this.world.user.authority,
      rigors: this.world.user.rigors.slice(),
      replay_truncated: truncated,
    };
    this._emit('hello_ack', this.helloAck, this.world.storedEventId || 1);
    this.eventId = Math.max(this.eventId, this.world.storedEventId || 1);

    // Task state is pushed right after the handshake so the workbench restores.
    var self = this;
    var task = this.world.tasks[0];
    if (task) {
      this._later(function () {
        self._emit('task.state', {
          task_id: task.task_id, status: task.status, progress: task.progress, counts: task.counts,
        }, self._nextEvent());
      }, 120);
    }
  };

  MockWebSocket.prototype._claim = function (p) {
    var self = this;
    var claims = p.claims || [];
    var source = p.source || 'page';

    if (!claims.length) {
      this._emit('error', { code: 'E_VALIDATION', message: 'claims 不能为空' }, this._nextEvent());
      return;
    }
    var claim = claims[0];
    var rigor = claim.rigor || this.world.user.preferences.default_rigor;
    if (rigor === 'lite' && this.world.user.authority !== 'cobuilder') {
      this._emit('error', { code: 'E_FORBIDDEN', message: '当前账号不可使用该档位', fact_id: claim.fact_id }, this._nextEvent());
      return;
    }

    var task = this.world.tasks.filter(function (t) {
      return t.external_task_id === claim.task_id;
    })[0];
    if (!task) {
      task = {
        task_id: 't_DEMO' + claim.task_id, external_task_id: claim.task_id,
        source: source, status: 'running', rigor: rigor, total_items: 0,
        progress: 0, counts: { total: 0, queued: 0, verifying: 0, ready: 0, blocked: 0, failed: 0, submitted: 0, archived: 0 },
        created_at: this.world.now, updated_at: this.world.now,
      };
      this.world.tasks.unshift(task);
    }

    var existing = this.world.itemDetail['it_' + claim.task_id + '_' + claim.fact_id];
    if (existing) {
      // 06 §3.3: idempotent hit sends item.updated, never item.created.
      this._emit('item.updated', { item: existing }, this._nextEvent());
      return;
    }

    var item = {
      item_id: 'it_' + claim.task_id + '_' + claim.fact_id,
      task_id: claim.task_id,
      fact_id: claim.fact_id,
      status: 'queued',
      adoption_status: '', rewritten_claim: '', illusion: null,
      explanation: '', evidence_links: [], version: 1,
      claim_text: claim.text || '', row_seq: this.world.items.length + 1, state: 'processing',
    };
    this.world.itemDetail[item.item_id] = item;
    this.world.items.push(item);
    task.total_items = (task.total_items || 0) + 1;

    this._emit('item.created', { item: item }, this._nextEvent());

    // Scripted progression: object → verifying → ready → item.result.
    // 03 §7.2 puts evidence marking between creation and review, so the demo
    // keeps the same order rather than jumping straight to a result.
    var script = this._script || defaultProgress(item, this.world);

    script.forEach(function (step) {
      self._later(function () {
        item.status = step.status;
        item.state = S.userState(step.status) ? S.userState(step.status).key : 'processing';
        if (step.adoption_status !== undefined) item.adoption_status = step.adoption_status;
        if (step.rewritten_claim !== undefined) item.rewritten_claim = step.rewritten_claim;
        if (step.explanation !== undefined) item.explanation = step.explanation;
        if (step.illusion !== undefined) item.illusion = step.illusion;
        if (step.evidence_links !== undefined) item.evidence_links = step.evidence_links;
        item.version += 1;
        self._emit(step.type || 'item.updated', { item: item }, self._nextEvent());
        task.counts = recount(self.world, task);
        task.progress = progressOf(task);
        self._emit('task.state', {
          task_id: task.task_id, status: task.status, progress: task.progress, counts: task.counts,
        }, self._nextEvent());
      }, step.at);
    });
  };

  MockWebSocket.prototype._review = function (p) {
    var item = this.world.itemDetail[p.item_id];
    if (!item) return;
    if (p.action === 'confirm') { item.status = 'confirmed'; item.state = 'done'; }
    else if (p.action === 'skip') { item.status = 'archived'; item.state = 'archived'; }
    else { item.status = 'editing'; item.state = 'done'; }
    item.version += 1;
    this._emit('item.updated', { item: item }, this._nextEvent());
    var task = this.world.tasks[0];
    if (task) {
      task.counts = recount(this.world, task);
      task.progress = progressOf(task);
      this._emit('task.state', {
        task_id: task.task_id, status: task.status, progress: task.progress, counts: task.counts,
      }, this._nextEvent());
      if (task.counts.queued + task.counts.verifying + task.counts.ready + task.counts.blocked === 0) {
        task.status = 'completed';
        this._emit('task.done', {
          task_id: task.task_id,
          summary: {
            total: task.counts.total, failed: task.counts.failed,
            submitted: task.counts.submitted, archived: task.counts.archived,
          },
        }, this._nextEvent());
      }
    }
  };

  MockWebSocket.prototype.close = function (code, reason) {
    this.readyState = 3;
    for (var i = 0; i < this._timers.length; i++) clearTimeout(this._timers[i]);
    this._timers = [];
    if (this.onclose) this.onclose({ code: code || 1000, reason: reason || '' });
  };

  /** Demo control: drop the connection as if the network failed. */
  MockWebSocket.prototype.simulateDrop = function () {
    this.readyState = 3;
    for (var i = 0; i < this._timers.length; i++) clearTimeout(this._timers[i]);
    this._timers = [];
    if (this.onclose) this.onclose({ code: 1006, reason: 'simulated drop' });
  };

  function progressOf(task) {
    var c = task.counts;
    if (!c.total) return 0;
    return (c.submitted + c.archived) / c.total;
  }

  function recount(world, task) {
    var mine = world.items.filter(function (x) { return x.task_id === task.external_task_id; });
    var c = { total: mine.length, queued: 0, verifying: 0, ready: 0, blocked: 0, failed: 0, submitted: 0, archived: 0 };
    mine.forEach(function (x) {
      if (x.status === 'retry_wait') c.queued += 1;
      else if (c[x.status] !== undefined) c[x.status] += 1;
    });
    return c;
  }

  function defaultProgress(item, world) {
    var sample = S.buildWorld().itemDetail['it_u_DEMO0001_208272_N0021'];
    return [
      { at: 500, status: 'verifying', type: 'item.updated' },
      {
        at: 1400, status: 'ready', type: 'item.result',
        adoption_status: sample.adoption_status,
        rewritten_claim: sample.rewritten_claim,
        explanation: sample.explanation,
        illusion: sample.illusion,
        evidence_links: sample.evidence_links,
      },
    ];
  }

  function connect(world, options) {
    return new MockWebSocket(world, options);
  }

  return {
    connect: connect,
    MockWebSocket: MockWebSocket,
    BACKOFF_MS: BACKOFF_MS,
    progressOf: progressOf,
    recount: recount,
  };
});
