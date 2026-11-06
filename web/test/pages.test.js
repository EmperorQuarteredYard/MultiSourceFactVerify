'use strict';

/**
 * Boots a static page (user site / admin console) inside the DOM stub and
 * renders every route. Catches runtime errors in view code that syntax checks
 * and unit tests cannot: missing helpers, bad element specs, thrown exceptions.
 *
 * This is a smoke test, not a rendering test: the stub has no layout engine.
 */

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const dom = require('../../tools/dom-stub.js');

const ROOT = path.resolve(__dirname, '..', '..');

function makeDocumentStub() {
  const d = dom.install();
  d.document._attach('root');
  d.document._attach('toasts');
  return d.document;
}

function loadPage(scripts) {
  makeDocumentStub();
  const context = {
    document: global.document,
    localStorage: global.localStorage,
    location: { hash: '', reload() {} },
    console,
    setTimeout,
    clearTimeout,
    setInterval,
    clearInterval,
    Promise,
    URL,
    URLSearchParams,
    Date,
    Math,
    JSON,
    Number,
    String,
    Object,
    Array,
    Error,
    RegExp,
    isNaN,
    parseInt,
    parseFloat,
    navigator: {},
    alert() {},
    FileReader: function () {},
  };
  context.window = context;
  context.global = context;
  context.self = context;
  context.addEventListener = () => {};
  context.fetch = global.fetch;

  vm.createContext(context);
  for (const rel of scripts) {
    const file = path.join(ROOT, rel);
    const code = fs.readFileSync(file, 'utf8');
    vm.runInContext(code, context, { filename: file });
  }
  return context;
}

const SHARED = [
  'web/shared/api/client.js',
  'web/shared/mock/contracts.js',
  'web/shared/mock/scenario.js',
  'web/shared/mock/api.js',
  'web/shared/ui/ui.js',
];

function routesForUser() {
  return [
    '#/login', '#/register', '#/tasks', '#/tasks/t_DEMO208272',
    '#/items/it_u_DEMO0001_208272_N0021', '#/items/it_u_DEMO0001_208272_N0023',
    '#/keys', '#/credits', '#/upload', '#/settings', '#/manual', '#/debug',
  ];
}

test('user site renders every route without throwing', async () => {
  const ctx = loadPage(SHARED.concat(['web/user/app.js']));
  assert.ok(ctx.MSFVUserApp, 'user app did not register');

  // Start unauthenticated, then authenticated, and hit every route.
  for (const authed of [false, true]) {
    if (authed) {
      ctx.localStorage.setItem(
        'msfv.user.session',
        JSON.stringify({ access_token: 'user', refresh_token: 'rf_user', user_id: 'u_DEMO0001' })
      );
      ctx.localStorage.setItem('msfv.user.me', JSON.stringify({ user_id: 'u_DEMO0001', authority: 'cobuilder', rigors: ['full', 'norm', 'lite'] }));
    }
    for (const route of routesForUser()) {
      if (!authed && route !== '#/login' && route !== '#/register') continue;
      ctx.location.hash = route;
      assert.doesNotThrow(() => ctx.MSFVUserApp.render(), `render failed at ${route} (authed=${authed})`);
      // Views paint asynchronously; let the mock timers drain.
      await new Promise((r) => setTimeout(r, 30));
    }
  }
});

test('admin console renders every route without throwing', async () => {
  const ctx = loadPage(SHARED.concat(['web/admin/app.js']));
  assert.ok(ctx.MSFVAdminApp, 'admin app did not register');
  ctx.localStorage.setItem(
    'msfv.admin.session',
    JSON.stringify({ access_token: 'admin', refresh_token: 'rf_admin', user_id: 'u_ADMIN001' })
  );
  const routes = [
    '#/login', '#/dashboard', '#/tools', '#/items', '#/items/it_u_DEMO0001_208272_N0021',
    '#/users', '#/users/u_DEMO0001', '#/audit', '#/prompts', '#/gaps',
  ];
  for (const route of routes) {
    ctx.location.hash = route;
    assert.doesNotThrow(() => ctx.MSFVAdminApp.render(), `render failed at ${route}`);
    await new Promise((r) => setTimeout(r, 30));
  }
});

test('sidepanel app renders every pane without throwing', async () => {
  const ctx = loadPage(SHARED.concat([
    'web/shared/mock/ws.js',
    'extension/src/selectors.js',
    'extension/src/evidence-probe.js',
    'extension/sidepanel/app.js',
  ]));
  assert.ok(ctx.MSFVPanelApp, 'sidepanel app did not register');
  assert.doesNotThrow(() => ctx.MSFVPanelApp.render(), 'initial render failed');
  await new Promise((r) => setTimeout(r, 300));
  for (const pane of ['workbench', 'config', 'logs', 'sample']) {
    ctx.MSFVPanelApp.showPane(pane);
    assert.doesNotThrow(() => ctx.MSFVPanelApp.render(), `render failed on pane ${pane}`);
    await new Promise((r) => setTimeout(r, 30));
  }
  ctx.MSFVPanelApp.dispose();
});
