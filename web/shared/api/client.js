/**
 * Shared request layer for the three front-ends (ALPHA-PLAN H-1 / H-4).
 *
 * One object answers "where does the data come from" for the user site, the
 * admin console and the extension side panel:
 *
 *   MSFV.client.configure({ mode: 'live', baseUrl: 'http://127.0.0.1:18080' })
 *   MSFV.client.request('GET', '/me')
 *
 * In `demo` mode every call is answered in the page by `web/shared/mock/api.js`
 * (which derives from `server/testdata/contracts/`); in `live` mode it is a real
 * `fetch`. Neither set of pages needs to know which one is on.
 *
 * What lives here and nowhere else:
 *   - the mode and the base URL (including the per-page override),
 *   - the bearer token, and the one automatic refresh-then-retry on 401,
 *   - `Idempotency-Key` for the writes 06 §1 requires it on,
 *   - one error shape, so views catch the same object in both modes,
 *   - the WebSocket factory H-3 needs (real socket in live, mock in demo).
 *
 * Path convention: paths are relative to `/api/v1` (`/me`, `/tasks?limit=50`).
 * Admin paths carry their own `/admin/v1` prefix and are routed beside it, since
 * `/admin/v1` does not live under `/api/v1`.
 */
(function (global, factory) {
  if (typeof module === 'object' && module.exports) {
    module.exports = factory(require('../mock/scenario.js'));
  } else {
    global.MSFV = global.MSFV || {};
    global.MSFV.client = factory(global.MSFV.scenario);
  }
})(typeof self !== 'undefined' ? self : this, function (S) {
  'use strict';

  // `globalThis` works in a browser page, a service worker, and a test harness.
  var G = typeof self !== 'undefined' ? self : globalThis;

  var DEFAULT_BASE = 'http://127.0.0.1:18080';
  var DEMO = 'demo';
  var LIVE = 'live';

  /** Writes that 06 §1 marks as requiring an Idempotency-Key. */
  var IDEMPOTENT_PATHS = [
    /^\/tasks$/,
    /^\/upload\/xlsx$/,
    /^\/feedback$/,
    /^\/items\/[^/]+\/retry$/,
    /^\/items\/[^/]+\/recheck$/,
    /^\/credits\/recharge$/,
  ];
  var WRITE_METHODS = { POST: true, PATCH: true, DELETE: true };

  var state = {
    mode: DEMO,
    baseUrl: DEFAULT_BASE,
    mock: null,
    session: null,
    fetch: null,
  };

  // ---- Small helpers ------------------------------------------------------

  function trimSlash(s) {
    return String(s || '').replace(/\/+$/, '');
  }

  /** Accepts `http://host`, `http://host/api/v1`, or either with a trailing `/`. */
  function normalizeBase(url) {
    var base = trimSlash(url && String(url).trim());
    if (!base) return DEFAULT_BASE;
    return /\/api\/v1$/i.test(base) ? base : base + '/api/v1';
  }

  /** The origin half of the base, i.e. what `/admin/v1/...` hangs off. */
  function originBase() {
    return normalizeBase(state.baseUrl).replace(/\/api\/v1$/i, '');
  }

  /** ws:// equivalent of the HTTP base (H-3). */
  function wsUrl() {
    return originBase().replace(/^http/i, 'ws') + '/api/v1/ws';
  }

  function isAdminPath(p) {
    return /^\/admin\/v1\//.test(p);
  }

  /** Absolute URL for a live call. */
  function resolveUrl(path) {
    return isAdminPath(path) ? originBase() + path : normalizeBase(state.baseUrl) + path;
  }

  /** RFC4122 v4, falling back to a random string outside a secure context. */
  function uuid() {
    var c = G.crypto;
    if (c && typeof c.randomUUID === 'function') {
      try { return c.randomUUID(); } catch (e) { /* insecure context */ }
    }
    if (c && typeof c.getRandomValues === 'function') {
      var b = new Uint8Array(16);
      c.getRandomValues(b);
      b[6] = (b[6] & 0x0f) | 0x40;
      b[8] = (b[8] & 0x3f) | 0x80;
      var hex = [];
      for (var i = 0; i < 16; i++) hex.push((b[i] + 0x100).toString(16).slice(1));
      return hex.slice(0, 4).join('') + '-' + hex.slice(4, 6).join('') + '-' +
        hex.slice(6, 8).join('') + '-' + hex.slice(8, 10).join('') + '-' + hex.slice(10, 16).join('');
    }
    return 'idem-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2, 10);
  }

  function needsIdempotencyKey(method, path) {
    if (!WRITE_METHODS[String(method || 'GET').toUpperCase()]) return false;
    var bare = String(path).split('?')[0];
    for (var i = 0; i < IDEMPOTENT_PATHS.length; i++) {
      if (IDEMPOTENT_PATHS[i].test(bare)) return true;
    }
    return false;
  }

  function apiError(status, data, fallback) {
    var err = new Error((data && data.message) || fallback || ('HTTP ' + status));
    err.code = (data && data.code) || 'E_HTTP';
    err.status = status;
    err.body = data || null;
    if (data && data.trace_id) err.trace_id = data.trace_id;
    return err;
  }

  /** Abort quickly instead of hanging when nothing is listening on the base. */
  function timedFetch(fetchImpl, url, init, ms) {
    if (typeof AbortController !== 'function') return fetchImpl(url, init);
    var ctrl = new AbortController();
    var timer = setTimeout(function () { ctrl.abort(); }, ms);
    init.signal = ctrl.signal;
    return fetchImpl(url, init).then(function (res) {
      clearTimeout(timer);
      return res;
    }, function (err) {
      clearTimeout(timer);
      throw apiError(0, {
        code: 'E_NETWORK',
        message: '无法连接服务端（' + url + '）：' + (err && err.message ? err.message : '网络错误'),
      });
    });
  }

  // ---- Configuration ------------------------------------------------------

  /**
   * Resolve the initial mode without any caller involvement.
   *
   * A page can pin it with `<body data-msfv-mode="live">`; otherwise `?api=`
   * wins; the default is demo so opening `index.html` from disk never depends on
   * a running server.
   */
  function detectMode() {
    try {
      if (typeof document !== 'undefined' && document.body) {
        var pinned = document.body.getAttribute('data-msfv-mode');
        if (pinned === LIVE || pinned === DEMO) return pinned;
      }
      var q = queryParams();
      if (q.get('api') === LIVE) return LIVE;
      if (q.get('api') === DEMO) return DEMO;
    } catch (e) { /* no location in a test harness */ }
    return DEMO;
  }

  function queryParams() {
    if (typeof location === 'undefined') return new URLSearchParams('');
    return new URLSearchParams(location.search || '');
  }

  function detectedBase() {
    try {
      var fromQuery = queryParams().get('apiBase');
      if (fromQuery) return normalizeBase(fromQuery);
    } catch (e) { /* ignore */ }
    return DEFAULT_BASE;
  }

  /**
   * configure({ mode, baseUrl, mock, session })
   *
   * `mock` is the object `MSFV.api.install()` returned (it also self-registers);
   * `session` is a `ui.store(...)` handle holding `{access_token, refresh_token}`.
   */
  function configure(options) {
    var opts = options || {};
    if (opts.mode === LIVE || opts.mode === DEMO) state.mode = opts.mode;
    if (opts.baseUrl) state.baseUrl = normalizeBase(opts.baseUrl);
    if (opts.mock) state.mock = opts.mock;
    if (opts.session) state.session = opts.session;
    return config();
  }

  function registerMock(mock) {
    state.mock = mock;
    return mock;
  }

  function attachSession(store) {
    state.session = store;
    return store;
  }

  /**
   * scoped(store) — a handle bound to its own session store, sharing the same
   * mode and base URL.
   *
   * A page has exactly one session, so the module singleton is right for the
   * three front-ends. Tests (and any screen that acts as two accounts at once)
   * need two clients with distinct tokens simultaneously; rebinding a global
   * store around each call would race. The session is therefore threaded
   * explicitly through the internal helpers below.
   */
  function scoped(store) {
    return {
      config: config,
      token: function () { return tokenOf(store); },
      refreshToken: function () { return refreshTokenOf(store); },
      clearSession: function () { clearSessionOf(store); },
      refresh: function () { return refreshWith(store); },
      request: function (method, path, body, options) {
        return requestAs(store, method, path, body, options);
      },
    };
  }

  function config() {
    return {
      mode: state.mode,
      live: state.mode === LIVE,
      baseUrl: normalizeBase(state.baseUrl),
      origin: originBase(),
      wsUrl: wsUrl(),
    };
  }

  // ---- Tokens -------------------------------------------------------------

  function sessionOf(store) {
    var bound = store || state.session;
    return bound ? bound.get('session', null) : null;
  }

  function tokenOf(store) {
    var s = sessionOf(store);
    return s && s.access_token ? s.access_token : null;
  }

  function refreshTokenOf(store) {
    var s = sessionOf(store);
    return s && s.refresh_token ? s.refresh_token : null;
  }

  function clearSessionOf(store) {
    var bound = store || state.session;
    if (!bound) return;
    bound.remove('session');
    bound.remove('me');
  }

  function token() { return tokenOf(state.session); }
  function refreshToken() { return refreshTokenOf(state.session); }
  function clearSession() { clearSessionOf(state.session); }

  // ---- Mock transport -----------------------------------------------------

  /**
   * Answer one request from the in-page mock.
   *
   * The mock also installs a global `fetch` shim, but that shim is process-wide;
   * calling the router directly keeps the mode switch observable and keeps the
   * error shape identical to live (rejected promise with `{code,status,body}`).
   */
  function requestMock(method, path, body, headers) {
    var mock = state.mock;
    if (!mock) {
      return Promise.reject(apiError(0, { code: 'E_NO_MOCK', message: '演示数据尚未加载（MSFV.api.install 未调用）' }));
    }
    if (typeof mock.route !== 'function') {
      return Promise.reject(apiError(0, { code: 'E_NO_ROUTE', message: '当前 mock 不支持直接路由' }));
    }
    var parsed = new URL(path, 'http://demo.local');
    var res = mock.route(method, parsed.pathname, parsed.searchParams, headers || {}, body);
    if (typeof mock.log === 'function') mock.log(method + ' ' + parsed.pathname + ' → ' + res.status);

    return new Promise(function (resolve, reject) {
      setTimeout(function () {
        if (res.ok) resolve(res.body);
        else reject(apiError(res.status, res.body));
      }, mock.latency === undefined ? 120 : mock.latency);
    });
  }

  function mockHeaders(opts, store) {
    var headers = {};
    var tok = tokenOf(store);
    if (tok) headers.Authorization = 'Bearer ' + tok;
    if (opts.apiKey) headers['X-Api-Key'] = opts.apiKey;
    if (opts.headers) Object.assign(headers, opts.headers);
    return headers;
  }

  // ---- Live transport -----------------------------------------------------

  function requestLive(method, path, body, opts) {
    var methodU = String(method || 'GET').toUpperCase();
    var store = opts.session || state.session;
    var headers = { 'Content-Type': 'application/json' };
    var tok = tokenOf(store);
    if (tok) headers.Authorization = 'Bearer ' + tok;
    if (opts.apiKey) headers['X-Api-Key'] = opts.apiKey;
    if (opts.headers) Object.assign(headers, opts.headers);
    if (needsIdempotencyKey(methodU, path) && !headers['Idempotency-Key']) {
      headers['Idempotency-Key'] = opts.idempotencyKey || uuid();
    }

    var url = resolveUrl(path);
    var init = { method: methodU, headers: headers };
    if (body !== undefined) init.body = JSON.stringify(body);

    var fetchImpl = opts.fetchImpl || state.fetch || G.fetch;
    if (typeof fetchImpl !== 'function') {
      return Promise.reject(apiError(0, { code: 'E_NO_FETCH', message: '当前环境没有 fetch' }));
    }

    return timedFetch(fetchImpl, url, init, opts.timeoutMs || 30000).then(function (res) {
      return res.text().then(function (text) {
        var data = null;
        if (text) {
          try { data = JSON.parse(text); } catch (e) { data = { message: text }; }
        }
        if (res.ok) return data;

        // One automatic refresh-and-retry (H-4). `skipRefresh` stops the loop;
        // the refresh call itself always carries it.
        //
        // The auth endpoints are excluded: a 401 from `/auth/refresh` means the
        // refresh token is dead, and a 401 from `/auth/login` means the password
        // was wrong — retrying either with the rotation would silently discard a
        // valid session of the same page. Under `/auth/` the caller handles it.
        var isAuth = /^\/auth\//.test(path);
        if (res.status === 401 && !isAuth && !opts.skipRefresh && !opts.retried && refreshTokenOf(store)) {
          return refreshWith(store).then(function () {
            return requestLive(methodU, path, body, Object.assign({}, opts, { retried: true }));
          });
        }
        if (res.status === 401 && !isAuth) clearSessionOf(store);
        throw apiError(res.status, data);
      });
    });
  }

  // ---- Public request -----------------------------------------------------

  /**
   * request(method, path, body, options)
   *
   * Options: { apiKey, headers, idempotencyKey, fetchImpl, timeoutMs,
   *            skipRefresh, retried, forceDemo, forceLive }.
   */
  function request(method, path, body, options) {
    return requestAs(state.session, method, path, body, options);
  }

  /** request bound to a specific session store; `session` may be null. */
  function requestAs(store, method, path, body, options) {
    var opts = Object.assign({}, options || {}, { session: store });
    var methodU = String(method || 'GET').toUpperCase();
    var fullPath = String(path).charAt(0) === '/' ? path : '/' + path;

    if (opts.forceDemo || (!opts.forceLive && state.mode === DEMO)) {
      return requestMock(methodU, fullPath, body, mockHeaders(opts, store));
    }
    return requestLive(methodU, fullPath, body, opts);
  }

  /**
   * Exchange the refresh token for a new pair (one-shot rotation, 06 §2.1).
   *
   * Only one exchange may be in flight: the server retires the old refresh token
   * on first use, so two concurrent 401s would make the second fail and log the
   * user out for no reason. Callers share the same promise.
   */
  function refresh() { return refreshWith(state.session); }

  function refreshWith(store) {
    var bound = store || state.session;
    // One exchange per session store: the old token is retired on first use, so
    // two concurrent 401s would make the second one fail and sign the user out.
    if (bound && bound.__msfvRefreshPromise) return bound.__msfvRefreshPromise;
    var rt = refreshTokenOf(bound);
    if (!rt) {
      return Promise.reject(apiError(401, { code: 'E_UNAUTHORIZED', message: '登录已过期，请重新登录' }));
    }
    var p = requestAs(bound, 'POST', '/auth/refresh', { refresh_token: rt }, { skipRefresh: true })
      .then(function (res) {
        if (bound) {
          bound.set('session', res);
          bound.__msfvRefreshPromise = null;
        }
        return res;
      }, function (err) {
        // A failed refresh lands the user on the login page rather than leaving
        // the UI half-authenticated.
        clearSessionOf(bound);
        if (bound) bound.__msfvRefreshPromise = null;
        throw err;
      });
    if (bound) bound.__msfvRefreshPromise = p;
    return p;
  }

  /**
   * _setTransport({ fetch }) is a test seam: a page uses the ambient fetch, but a
   * suite that asserts on request bodies needs to substitute one without
   * patching a global. Not part of the page API.
   */
  function _setTransport(opts) {
    if (opts && opts.fetch) state.fetch = opts.fetch;
  }

  // ---- WebSocket (H-3) ----------------------------------------------------

  /**
   * openSocket(world, options) returns the same surface the side panel already
   * uses (`onopen` / `onmessage` / `onclose` / `send` / `close`): the scripted
   * mock socket in demo mode, a real `WebSocket` in live mode.
   *
   * `options.wsModule` overrides the mock module (tests pass the require()d one);
   * `options.WebSocketImpl` overrides the constructor (tests pass a fake).
   */
  function openSocket(world, options) {
    var opts = options || {};
    if (state.mode === DEMO) {
      var wsMod = opts.wsModule || (G.MSFV && G.MSFV.ws) ||
        (typeof require === 'function' ? require('../mock/ws.js') : null);
      if (!wsMod) throw new Error('MSFV.ws 未加载，无法建立演示连接');
      return wsMod.connect(world, opts);
    }
    var Ctor = opts.WebSocketImpl || G.WebSocket;
    if (typeof Ctor !== 'function') throw new Error('当前环境没有 WebSocket');
    return new Ctor(wsUrl());
  }

  // ---- Boot ---------------------------------------------------------------

  state.mode = detectMode();
  state.baseUrl = detectedBase();

  return {
    DEMO: DEMO,
    LIVE: LIVE,
    DEFAULT_BASE: DEFAULT_BASE,
    configure: configure,
    config: config,
    registerMock: registerMock,
    attachSession: attachSession,
    scoped: scoped,
    token: token,
    refreshToken: refreshToken,
    refresh: refresh,
    clearSession: clearSession,
    request: request,
    openSocket: openSocket,
    normalizeBase: normalizeBase,
    resolveUrl: resolveUrl,
    needsIdempotencyKey: needsIdempotencyKey,
    uuid: uuid,
    _state: state,
    _setTransport: _setTransport,
  };
});
