/**
 * 管理端。
 *
 * 同进程独立页面（ADR-039）：复用用户登录接口拿到 JWT，再用 GET /me 的
 * `role` 判断是否放行；普通账号看到 403 页。
 *
 * 展示原则是 05 §2.9「尽可能多地展示数据」：能让运营判断三件事 ——
 * 计费是否正常、该用哪家模型、下一步做什么。因此这里刻意显示用户端
 * 被剔除的 argument / provider / prompt_version / detail。
 */
(function () {
  'use strict';

  var S = MSFV.scenario;
  var ui = MSFV.ui;
  var h = ui.h;

  var toasts = document.getElementById('toasts');
  var root = document.getElementById('root');
  var session = ui.store('admin');
  var mock = MSFV.api.install({
    log: function (line) { if (window.console) console.debug('[mock-admin] ' + line); },
  });
  var client = MSFV.client;
  client.configure({ session: session, mock: mock });
  var app = { me: null };

  function token() {
    return client.token();
  }

  /**
   * 管理端路径带自己的 `/admin/v1` 前缀，共享层按前缀决定是否拼 `/api/v1`
   * （后者不挂在 `/api/v1` 下）。
   */
  function request(method, path, body) {
    return client.request(method, path, body);
  }

  function toast(msg, tone) { ui.toast(toasts, msg, tone); }

  // ---- Login / 403 --------------------------------------------------------

  function loginView(outlet) {
    var err = h('div.form-error', { style: { display: 'none' } });
    var email = h('input', { type: 'email', value: 'admin@example.com' });
    var password = h('input', { type: 'password', value: 'Passw0rd!2026' });

    var submit = function (e) {
      e.preventDefault();
      err.style.display = 'none';
      request('POST', '/auth/login', { email: email.value, password: password.value })
        .then(function (res) {
          session.set('session', res);
          return request('GET', '/me');
        })
        .then(function (me) {
          if (me.role !== 'admin') {
            session.remove('session');
            throw { code: 'E_FORBIDDEN', message: '该账号不是管理员', status: 403 };
          }
          session.set('me', me);
          location.hash = '#/dashboard';
          render();
        })
        .catch(function (e2) {
          err.textContent = (e2.code ? e2.code + ' · ' : '') + e2.message;
          err.style.display = 'block';
        });
    };

    ui.mount(outlet, h('div.login-shell', {}, [
      h('form.card.login-card', { onsubmit: submit }, [
        h('h1', {}, '管理端登录'),
        h('p.lead', {}, '与用户站共用登录接口；登录后以 GET /me 的 role 判定是否为管理员（ADR-039）。'),
        err,
        h('label.field', {}, [h('span', {}, '邮箱'), email]),
        h('label.field', {}, [h('span', {}, '密码'), password]),
        h('button.primary', { type: 'submit', style: { width: '100%' } }, '登录'),
        h('p.small.faint', { style: { marginTop: '10px' } },
          '演示：admin@example.com（管理员）/ invitee@example.com（普通用户，将看到 403）'),
      ]),
    ]));
  }

  function forbiddenView(outlet) {
    var retry = function () {
      session.remove('session');
      session.remove('me');
      location.hash = '#/login';
      render();
    };
    ui.mount(outlet, h('div.login-shell', {}, h('div.card.login-card', {}, [
      h('h1', {}, '403 无权限'),
      h('p.lead', {}, '当前账号不是管理员。普通账号访问 /admin/v1/* 会得到 E_FORBIDDEN（05 §2.8）。'),
      h('pre.small', {
        style: { background: 'var(--surface-2)', padding: '10px', borderRadius: 'var(--radius-sm)' },
      }, JSON.stringify({ code: 'E_FORBIDDEN', message: '需要管理员权限' }, null, 2)),
      h('button.primary', { onclick: retry }, '换一个账号登录'),
    ])));
  }

  // ---- Shell -------------------------------------------------------------

  var NAV = [
    { href: '#/dashboard', label: '仪表盘' },
    { href: '#/tools', label: '工具与成本' },
    { href: '#/items', label: '条目查询' },
    { href: '#/users', label: '用户' },
    { href: '#/audit', label: '审计日志' },
    { href: '#/prompts', label: '提示词（只读）' },
  ];

  function shell(active, content) {
    return h('div.app', {}, [
      modeBar(),
      h('header.topbar', {}, [
        h('span.brand', {}, '多源事实核验'),
        h('span.badge.danger', {}, '管理端'),
        h('span.spacer'),
        h('span.faint.small', {}, (app.me && app.me.email) || session.get('me', {}).email || ''),
        h('button.small.ghost', {
          onclick: function () {
            session.remove('session');
            session.remove('me');
            app.me = null;
            location.hash = '#/login';
            render();
          },
        }, '登出'),
      ]),
      h('div.layout', {}, [
        h('aside.sidebar', {}, [
          h('div.group-label', {}, '运营'),
          NAV.map(function (n) {
            return h('a', { href: n.href, class: active.indexOf(n.href) === 0 ? 'active' : '' }, n.label);
          }),
          h('div.group-label', {}, '缺口对照'),
          h('a', { href: '#/gaps' }, '接口清单'),
        ]),
        h('main.main', {}, content),
      ]),
    ]);
  }

  function modeBar() {
    var cfg = client.config();
    if (!cfg.live) {
      return h('div.demo-bar', {}, [
        h('strong', {}, '演示模式'),
        h('span.hint', {}, '数据来自页面内 mock；管理端可见 argument / provider / prompt_version / detail（05 §2.9）。'),
        h('span.spacer'),
        h('button.small', {
          onclick: function () { mock.reset(); toast('演示数据已重置'); render(); },
        }, '重置数据'),
      ]);
    }
    return h('div.demo-bar', { class: 'live' }, [
      h('strong', {}, '已连接后端'),
      h('span.hint', {}, cfg.baseUrl),
      h('span.spacer'),
      h('button.small', {
        onclick: function () { location.search = '?api=demo'; },
      }, '切回演示'),
    ]);
  }

  function page(title, sub, children) {
    return h('div', {}, [
      h('div.page-head', {}, [h('h1', {}, title), sub ? h('span.sub', {}, sub) : null]),
      children,
    ]);
  }

  function stat(label, value, hint) {
    return h('div.stat', {}, [
      h('div.label', {}, label),
      h('div.value', {}, String(value)),
      hint ? h('div.hint', {}, hint) : null,
    ]);
  }

  // ---- Dashboard（05 §2.2、§2.3、§2.9） -----------------------------------

  function dashboardView(outlet) {
    ui.mount(outlet, page('仪表盘', '计费是否正常、该用哪家模型、下一步做什么', h('div', {}, '加载中…')));

    Promise.all([
      request('GET', '/admin/v1/stats'),
      request('GET', '/admin/v1/billing'),
      request('GET', '/admin/v1/providers'),
      request('GET', '/admin/v1/quota'),
    ]).then(function (res) {
      var stats = res[0], billing = res[1], providers = res[2], quota = res[3];
      var c = stats.counts;
      var tightest = quota.snapshots.filter(function (s) { return s.window_kind === quota.tightest; })[0];

      ui.mount(outlet, page('仪表盘', '计费是否正常、该用哪家模型、下一步做什么', [
        h('div.grid.cols-4', { style: { marginBottom: '14px' } }, [
          stat('用户', c.users),
          stat('任务', c.tasks),
          stat('条目', ui.fmtNum(c.items)),
          stat('失败条目', c.failed, 'failed / 总数 = ' + ui.fmtPct(c.failed / Math.max(c.items, 1), 1)),
        ]),
        h('div.grid.cols-4', { style: { marginBottom: '14px' } }, [
          stat('待人工确认', c.ready, 'ready 不推进进度'),
          stat('预算触顶', c.budget_exhausted, 'budget_exhausted 条目'),
          stat('当日消费', billing.today.consumed, '积分'),
          stat('失败不计费', billing.today.failed_unbilled, '今日 failed'),
        ]),

        h('div.grid.cols-2', {}, [
          h('div.card', {}, [
            h('h2', {}, '按通道的调用与失败'),
            h('table', {}, [
              h('thead', {}, h('tr', {}, [h('th', {}, 'provider'), h('th.num', {}, '调用'), h('th.num', {}, '失败'), h('th.num', {}, '失败率')])),
              h('tbody', {}, stats.providers.map(function (p) {
                return h('tr', {}, [
                  h('td.mono', {}, p.provider),
                  h('td.num', {}, ui.fmtNum(p.calls)),
                  h('td.num', {}, ui.fmtNum(p.failures)),
                  h('td.num', {}, ui.fmtPct(p.failures / Math.max(p.calls, 1), 1)),
                ]);
              })),
            ]),
            h('p.small.faint', { style: { marginTop: '8px' } }, '备用通道占比超过 15% 持续一天应排查（05 §2.2）。'),
          ]),

          h('div.card', {}, [
            h('h2', {}, '余额分布'),
            h('table', {}, [
              h('thead', {}, h('tr', {}, [h('th', {}, '余额区间'), h('th.num', {}, '用户数')])),
              h('tbody', {}, billing.balance_buckets.map(function (b) {
                return h('tr', {}, [h('td', {}, b.label), h('td.num', {}, String(b.count))]);
              })),
            ]),
            h('div.row.small.muted', { style: { marginTop: '8px' } }, [
              h('span', {}, '近 30 天消费 ' + ui.fmtNum(billing.window_30d.consumed) + ' 积分'),
              h('span', {}, '·'),
              h('span', {}, '条目 ' + ui.fmtNum(billing.window_30d.items)),
              h('span', {}, '·'),
              h('span', {}, '赠送 ' + billing.today.granted + ' / 退款 ' + billing.today.refunded),
            ]),
          ]),
        ]),

        h('div.card', {}, [
          h('h2', {}, '通道额度水位（B9）'),
          h('p.small.faint', {}, '百分比来自上游 /v1/usage（实测），金额与条目数是换算值；水位取最紧的窗口 max(rolling, weekly, monthly)。'),
          tightest ? h('div.banner', {
            class: tightest.percent >= 85 ? 'danger' : tightest.percent >= 70 ? 'warn' : 'info',
          }, [
            h('strong', {}, '最紧窗口：' + windowLabel(tightest.window_kind)),
            h('span', {}, tightest.percent + '% · 重置于 ' + ui.fmtTime(tightest.resets_at)),
            tightest.stale ? h('span.badge.warn', {}, '数据过期') : null,
          ]) : null,
          h('table', {}, [
            h('thead', {}, h('tr', {}, [
              h('th', {}, '窗口'), h('th.num', {}, '已用'), h('th', {}, '水位'),
              h('th', {}, '重置'), h('th', {}, '来源'),
            ])),
            h('tbody', {}, quota.snapshots.map(function (snap) {
              return h('tr', {}, [
                h('td', {}, windowLabel(snap.window_kind)),
                h('td.num', {}, snap.percent + '%'),
                h('td', { style: { minWidth: '120px' } }, h('div.progress', {}, h('i', {
                  style: {
                    width: Math.min(snap.percent, 100) + '%',
                    background: snap.percent >= 85 ? 'var(--danger)' : snap.percent >= 70 ? 'var(--warn)' : 'var(--accent)',
                  },
                }))),
                h('td.small', {}, ui.fmtTime(snap.resets_at)),
                h('td', {}, [
                  h('span.chip', {}, snap.source === 'api' ? '实测' : '估算'),
                  snap.stale ? h('span.badge.warn', {}, '过期') : null,
                ]),
              ]);
            })),
          ]),
        ]),

        h('div.card', {}, [
          h('h2', {}, '模型与成本（按 provider + model + prompt_version 聚合）'),
          h('table', {}, [
            h('thead', {}, h('tr', {}, [
              h('th', {}, 'provider'), h('th', {}, 'model'), h('th', {}, 'prompt_version'),
              h('th.num', {}, '调用'), h('th.num', {}, '成功率'), h('th.num', {}, 'token'),
              h('th.num', {}, 'P50 延迟'),
            ])),
            h('tbody', {}, providers.groups.map(function (g) {
              return h('tr', {}, [
                h('td.mono', {}, g.provider),
                h('td.mono.small', {}, g.model),
                h('td.mono.small', {}, g.prompt_version),
                h('td.num', {}, ui.fmtNum(g.calls)),
                h('td.num', {}, ui.fmtPct(g.success_rate, 1)),
                h('td.num', {}, ui.fmtNum(g.tokens)),
                h('td.num', {}, (g.p50_latency_ms / 1000).toFixed(1) + 's'),
              ]);
            })),
          ]),
          h('p.small.faint', { style: { marginTop: '8px' } },
            '响应成功率、解析成功率与重试率都以 (prompt_version, server_version) 为键，用于区分提示词退化与服务端退化。'),
        ]),
      ]));
    }).catch(showError);
  }

  function windowLabel(kind) {
    return { rolling: '5 小时', weekly: '本周', monthly: '本月' }[kind] || kind;
  }

  // ---- Tool spend（09 §8、08 §4） -----------------------------------------

  function toolsView(outlet, ctx) {
    var kind = (ctx.query && ctx.query.get('kind')) || '';
    var summarySlot = h('div', {}, '加载中…');
    var callsSlot = h('div', {}, '加载中…');

    function load() {
      request('GET', '/admin/v1/tool-usage').then(function (u) {
        ui.mount(summarySlot, toolSummary(u));
      }).catch(showError);

      request('GET', '/admin/v1/tool-calls?limit=200' + (kind ? '&kind=' + kind : ''))
        .then(function (data) {
          ui.mount(callsSlot, data.calls.length ? h('table', {}, [
            h('thead', {}, h('tr', {}, [
              h('th', {}, '时间'), h('th', {}, '类型'), h('th', {}, '条目'),
              h('th', {}, '目标'), h('th', {}, '缓存'), h('th.num', {}, '结果'),
              h('th.num', {}, '字符'), h('th.num', {}, '耗时'), h('th', {}, '错误'),
            ])),
            h('tbody', {}, data.calls.map(function (c) {
              return h('tr', {}, [
                h('td.small.nowrap', {}, ui.fmtTime(c.created_at)),
                h('td', {}, toolKindBadge(c.kind)),
                h('td.mono.small', {}, h('a', { href: '#/items/' + c.item_id }, c.fact_id)),
                h('td.mono.small', {}, h('div', { style: { maxWidth: '380px', wordBreak: 'break-all' } }, c.target)),
                h('td', {}, c.from_cache ? h('span.badge.ok', {}, '命中') : h('span.faint', {}, '未命中')),
                h('td.num', {}, String(c.result_count)),
                h('td.num', {}, ui.fmtNum(c.chars_out)),
                h('td.num', {}, c.latency_ms + ' ms'),
                h('td', {}, c.error_code ? h('span.badge.danger', {}, c.error_code) : h('span.faint', {}, '—')),
              ]);
            })),
          ]) : h('div.table-empty', {}, '该筛选下没有工具调用。'));
        })
        .catch(showError);
    }

    ui.mount(outlet, page('工具与成本', 'search / fetch 按次计价，与模型 token 分开统计（09 §8）', [
      summarySlot,
      h('div.card.flush', {}, [
        h('div.card-head', {}, [
          h('h2', {}, '调用明细'),
          h('span.spacer'),
          h('div.segmented', {}, [
            { v: '', l: '全部' }, { v: 'search', l: 'search' }, { v: 'fetch', l: 'fetch' },
          ].map(function (opt) {
            return h('button', {
              class: kind === opt.v ? 'on' : '',
              onclick: function () { location.hash = '#/tools' + (opt.v ? '?kind=' + opt.v : ''); render(); },
            }, opt.l);
          })),
        ]),
        callsSlot,
      ]),
      h('div.card', {}, [
        h('h2', {}, '口径'),
        h('ul.small.muted', {}, [
          h('li', {}, 'search / fetch 都是上游按调用次数计费，没有峰谷区分；模型按 token 计费，缓存命中与未命中单价差 50 倍。'),
          h('li', {}, '缓存命中同样记一行：否则无法证明缓存生效，也测不出它省了多少。'),
          h('li', {}, '成本是观测值，不影响用户扣费——扣费按条目单价（09 §2）。'),
          h('li', {}, '成本列从 migration 0004 起才有值；更早的条目拆分为 0。'),
        ]),
      ]),
    ]));

    load();
  }

  function toolSummary(u) {
    var t = u.totals;
    var c = u.cost;
    var total = c.total_micros || 1;
    var toolPct = Math.round(c.tool_micros / total * 100);
    var modelPct = 100 - toolPct;
    var calls = t.searches + t.fetches;

    return [
      h('div.grid.cols-4', { style: { marginBottom: '14px' } }, [
        stat('调用次数', ui.fmtNum(calls), t.searches + ' 检索 · ' + t.fetches + ' 抓取'),
        stat('缓存命中率', ui.fmtPct(t.cache_hit_rate, 1), t.cache_hits + ' 次命中'),
        stat('工具成本', yuan(c.tool_micros), '¥' + u.rates.search_per_call + '/次 · ¥' + u.rates.fetch_per_call + '/次'),
        stat('模型成本', yuan(c.model_micros), 'tokens'),
      ]),

      h('div.card', {}, [
        h('h2', {}, '成本构成'),
        h('p.small.faint', {}, '窗口 ' + ui.fmtTime(u.since) + ' 起（' + u.window + '）。工具与模型分开计价，比例决定该优化哪一侧。'),
        h('div', { style: { display: 'flex', height: '18px', borderRadius: '999px', overflow: 'hidden', border: '1px solid var(--border)' } }, [
          h('div', {
            style: { width: toolPct + '%', background: 'var(--warn)' },
            title: '工具 ¥' + (c.tool_micros / 1e6).toFixed(4),
          }),
          h('div', {
            style: { width: modelPct + '%', background: 'var(--accent)' },
            title: '模型 ¥' + (c.model_micros / 1e6).toFixed(4),
          }),
        ]),
        h('div.row.small', { style: { marginTop: '8px' } }, [
          h('span', {}, [h('span.badge.warn', {}, '工具'), ' ' + toolPct + '% · ' + yuan(c.tool_micros)]),
          h('span', {}, [h('span.badge.info', {}, '模型'), ' ' + modelPct + '% · ' + yuan(c.model_micros)]),
          h('span.spacer'),
          h('span.muted', {}, '合计 ' + yuan(c.total_micros)),
        ]),
        toolPct >= 50
          ? h('div.banner.warn', { style: { marginTop: '12px' } }, [
              h('strong', {}, '工具成本占大头'),
              h('span', {}, '优先压 fetch 次数与抓取正文长度，而不是调档位。'),
            ])
          : null,
      ]),

      h('div.grid.cols-2', {}, [
        h('div.card', {}, [
          h('h2', {}, '缓存命中率趋势'),
          h('p.small.faint', {}, '按天。改缓存策略后看这条，而不是只看今天的数字。'),
          u.per_day.length ? h('table', {}, [
            h('thead', {}, h('tr', {}, [
              h('th', {}, '日期'), h('th.num', {}, 'search'), h('th.num', {}, 'fetch'),
              h('th.num', {}, '命中'), h('th.num', {}, '命中率'),
            ])),
            h('tbody', {}, u.per_day.map(function (d) {
              return h('tr', {}, [
                h('td.mono.small', {}, d.day),
                h('td.num', {}, String(d.searches)),
                h('td.num', {}, String(d.fetches)),
                h('td.num', {}, String(d.cache_hits)),
                h('td.num', {}, d.cache_hit_rate),
              ]);
            })),
          ]) : h('p.faint.small', {}, '该窗口没有数据。'),
        ]),

        h('div.card', {}, [
          h('h2', {}, '抓取最多的域名'),
          h('p.small.faint', {}, '同一域名反复抓取是最直接的缓存与预算优化点。'),
          u.top_domains.length ? h('table', {}, [
            h('thead', {}, h('tr', {}, [
              h('th', {}, '域名'), h('th.num', {}, '抓取'), h('th.num', {}, '缓存命中'),
            ])),
            h('tbody', {}, u.top_domains.slice(0, 10).map(function (d) {
              return h('tr', {}, [
                h('td.mono.small', {}, d.domain),
                h('td.num', {}, String(d.calls)),
                h('td.num', {}, String(d.cache_hits)),
              ]);
            })),
          ]) : h('p.faint.small', {}, '该窗口没有 fetch 调用。'),
        ]),
      ]),
    ];
  }

  // ---- Items（05 §2.9） ---------------------------------------------------

  function itemsView(outlet, ctx) {
    var q = (ctx.query && ctx.query.get('q')) || '';
    var status = (ctx.query && ctx.query.get('status')) || '';
    var search = h('input', { type: 'text', value: q, placeholder: 'fact_id / item_id' });
    var listSlot = h('div', {}, '加载中…');

    // 管理端看内部状态，不看用户四态：`status=` 是 GET /admin/v1/items 的过滤键，
    // 取值来自 02 §5.1 的内部枚举。
    var STATUSES = [
      { v: '', l: '全部' }, { v: 'queued', l: 'queued' }, { v: 'verifying', l: 'verifying' },
      { v: 'ready', l: 'ready' }, { v: 'failed', l: 'failed' }, { v: 'blocked', l: 'blocked' },
      { v: 'submitted', l: 'submitted' }, { v: 'archived', l: 'archived' },
    ];

    function load() {
      var params = [];
      if (search.value.trim()) params.push('q=' + encodeURIComponent(search.value.trim()));
      if (status) params.push('status=' + encodeURIComponent(status));
      return request('GET', '/admin/v1/items' + (params.length ? '?' + params.join('&') : ''))
        .then(function (data) {
          ui.mount(listSlot, data.items.length ? h('table', {}, [
            h('thead', {}, h('tr', {}, [
              h('th', {}, 'Fact ID'), h('th', {}, 'item_id'), h('th', {}, '陈述'),
              h('th', {}, '状态'), h('th', {}, '采纳'), h('th', {}, '版本'),
            ])),
            h('tbody', {}, data.items.map(function (it) {
              return h('tr', { style: { cursor: 'pointer' }, onclick: function () { location.hash = '#/items/' + it.item_id; } }, [
                h('td.mono', {}, it.fact_id),
                h('td.mono.small', {}, it.item_id),
                h('td', {}, h('div', { style: { maxWidth: '380px' } }, it.claim_text || '—')),
                h('td', {}, h('span.badge', {}, it.status)),
                h('td', {}, ui.adoptionBadge(it.adoption_status)),
                h('td.num', {}, 'v' + it.version),
              ]);
            })),
          ]) : h('div.table-empty', {}, '没有匹配的条目'));
        })
        .catch(showError);
    }

    ui.mount(outlet, page('条目查询', '管理端可见用户端被剔除的字段', [
      h('div.card', {}, [
        h('div.row', {}, [
          search,
          h('button.primary', {
            onclick: function () { location.hash = '#/items?q=' + encodeURIComponent(search.value.trim()) + (status ? '&status=' + status : ''); render(); },
          }, '搜索'),
          h('div.segmented', {}, STATUSES.map(function (opt) {
            return h('button', {
              class: status === opt.v ? 'on' : '',
              onclick: function () {
                var parts = [];
                if (search.value.trim()) parts.push('q=' + encodeURIComponent(search.value.trim()));
                if (opt.v) parts.push('status=' + opt.v);
                location.hash = '#/items' + (parts.length ? '?' + parts.join('&') : '');
                render();
              },
            }, opt.l);
          })),
        ]),
        h('p.small.faint', { style: { marginTop: '8px' } },
          'GET /admin/v1/items 只取当前版本（attempt = 0），按 fact_id / item_id 搜索，可按内部状态、任务、用户与时间筛选。'),
      ]),
      h('div.card.flush', {}, listSlot),
    ]));

    load();
  }

  function itemDetailView(outlet, ctx) {
    var itemId = ctx.params[0];
    ui.mount(outlet, page('条目', itemId, h('div.card', {}, '加载中…')));
    request('GET', '/admin/v1/items/' + encodeURIComponent(itemId)).then(function (it) {
      ui.mount(outlet, page('条目 ' + it.fact_id, 'item_id ' + it.item_id, [
        h('div.row', { style: { marginBottom: '10px' } }, [
          h('button.small', { onclick: function () { location.hash = '#/items'; } }, '返回列表'),
          h('span.badge', {}, it.status),
          ui.adoptionBadge(it.adoption_status),
        ]),

        h('div.card', {}, [
          h('h2', {}, '用户可见部分'),
          h('p.claim-text', {}, it.claim_text),
          it.rewritten_claim ? h('p', {}, [h('span.small.muted', {}, '改写后：'), it.rewritten_claim]) : null,
          h('h3', { style: { margin: '10px 0 4px' } }, '查证说明（explanation）'),
          h('div.explanation', {}, it.explanation),
        ]),

        h('div.card', {}, [
          h('h2', {}, '内部字段（仅管理端）'),
          h('p.small.faint', {}, '用户端 DTO 不存在这些键；这里同时用两列展示，便于逐项对照契约（errors.detail.user_absent）。'),
          fieldTable([
            ['provider（模型通道）', it.provider],
            ['prompt_version', it.prompt_version],
            ['rigor', it.rigor],
            ['attempt', it.attempt],
            ['row_seq', it.row_seq],
            ['workflow', it.workflow],
            ['search_calls', it.search_calls],
            ['fetch_calls', it.fetch_calls],
            ['tokens_total', it.tokens_total],
            ['budget_exhausted', it.budget_exhausted ? 'true' : 'false'],
            ['retry_count', it.retry_count],
            ['manual_retry_count', it.manual_retry_count],
            ['last_error_code', it.last_error_code || '—'],
            ['created_at', ui.fmtTime(it.created_at)],
          ]),
        ]),

        h('div.card', {}, [
          h('h2', {}, 'argument（用户端不下发，B5）'),
          h('p.small.faint', {}, '这是拼装 explanation 的原始论证文本。用户能看到说明里的论证内容，但看不到「哪条链接对应哪段」。'),
          h('div.explanation', {}, it.argument || '—'),
        ]),

        toolSpendCard(it),
        toolCallsCard(it),

        h('div.card', {}, [
          h('h2', {}, 'detail'),
          h('pre.small', {
            style: {
              background: 'var(--surface-2)', padding: '10px',
              borderRadius: 'var(--radius-sm)', overflowX: 'auto',
            },
          }, JSON.stringify(it.detail, null, 2)),
        ]),
      ]));
    }).catch(showError);

    function fieldTable(rows) {
      return h('table', {}, [
        h('thead', {}, h('tr', {}, [h('th', {}, '字段'), h('th', {}, '值')])),
        h('tbody', {}, rows.map(function (pair) {
          return h('tr', {}, [h('td.mono.small', {}, pair[0]), h('td.mono.small', {}, String(pair[1]))]);
        })),
      ]);
    }

    // ---- Tool spend (09 §8) ---------------------------------------------

    function toolSpendCard(it) {
      var cost = it.tool_cost;
      if (!cost) {
        return h('div.card', {}, [
          h('h2', {}, '工具成本'),
          h('p.small.faint', {}, '这条还没有成本记录。'),
        ]);
      }
      var total = cost.tool_cost_micros + cost.model_cost_micros;
      var toolPct = total > 0 ? Math.round(cost.tool_cost_micros / total * 100) : 0;
      return h('div.card', {}, [
        h('h2', {}, '工具成本'),
        h('p.small.faint', {}, 'search / fetch 按次计价（无峰谷），模型按 token 计价；两者分开记，才能回答「贵在检索还是贵在 token」。'),
        h('div.grid.cols-3', { style: { marginBottom: '10px' } }, [
          h('div.stat', {}, [
            h('div.label', {}, '工具（' + cost.search_calls + ' 检索 + ' + cost.fetch_calls + ' 抓取）'),
            h('div.value', {}, yuan(cost.tool_cost_micros)),
            h('div.hint', {}, toolPct + '% of 总成本'),
          ]),
          h('div.stat', {}, [
            h('div.label', {}, '模型（' + ui.fmtNum(cost.tokens_in) + ' in / ' + ui.fmtNum(cost.tokens_out) + ' out）'),
            h('div.value', {}, yuan(cost.model_cost_micros)),
            h('div.hint', {}, (100 - toolPct) + '% of 总成本'),
          ]),
          h('div.stat', {}, [
            h('div.label', {}, '合计'),
            h('div.value', {}, yuan(total)),
            h('div.hint', {}, '积分收入按条目单价，与这里无关（09 §2）'),
          ]),
        ]),
        cost.has_cost_detail
          ? null
          : h('div.banner.warn', {}, '这条成本记录早于 migration 0004，没有拆分值。'),
      ]);
    }

    function toolCallsCard(it) {
      var calls = it.tool_calls || [];
      return h('div.card.flush', {}, [
        h('div.card-head', {}, [
          h('h2', {}, '工具调用明细（' + calls.length + '）'),
          h('span.spacer'),
          h('span.small.faint', {}, '来自 tool_call_logs（migration 0004）'),
        ]),
        calls.length ? h('table', {}, [
          h('thead', {}, h('tr', {}, [
            h('th', {}, '类型'), h('th', {}, '目标'), h('th', {}, '缓存'),
            h('th.num', {}, '结果数'), h('th.num', {}, '字符'), h('th.num', {}, '耗时'),
            h('th', {}, '错误'),
          ])),
          h('tbody', {}, calls.map(function (c) {
            return h('tr', {}, [
              h('td', {}, toolKindBadge(c.kind)),
              h('td.mono.small', {}, h('div', { style: { maxWidth: '420px', wordBreak: 'break-all' } }, c.target)),
              h('td', {}, c.from_cache ? h('span.badge.ok', {}, '命中') : h('span.faint', {}, '未命中')),
              h('td.num', {}, String(c.result_count)),
              h('td.num', {}, ui.fmtNum(c.chars_out)),
              h('td.num', {}, c.latency_ms + ' ms'),
              h('td', {}, c.error_code ? h('span.badge.danger', {}, c.error_code) : h('span.faint', {}, '—')),
            ]);
          })),
        ]) : h('div.table-empty', {}, '这条没有工具调用记录（例如 lite 档且未检索）。'),
      ]);
    }
  }

  function yuan(micros) {
    return '¥' + (micros / 1e6).toFixed(4);
  }

  function toolKindBadge(kind) {
    return h('span.badge', { class: kind === 'fetch' ? 'info' : '' }, kind === 'fetch' ? 'fetch' : 'search');
  }

  // ---- Users（05 §2.4） ---------------------------------------------------

  function usersView(outlet, ctx) {
    var q = (ctx.query && ctx.query.get('q')) || '';
    var search = h('input', { type: 'text', value: q, placeholder: '邮箱或 user_id' });
    var listSlot = h('div', {}, '加载中…');

    function load() {
      return request('GET', '/admin/v1/users' + (search.value.trim() ? '?q=' + encodeURIComponent(search.value.trim()) : ''))
        .then(function (data) {
          ui.mount(listSlot, data.users.length ? h('table', {}, [
            h('thead', {}, h('tr', {}, [
              h('th', {}, '邮箱'), h('th', {}, 'user_id'), h('th', {}, '等级'),
              h('th', {}, '角色'), h('th', {}, '余额'), h('th', {}, '注册方式'), h('th', {}, ''),
            ])),
            h('tbody', {}, data.users.map(function (u) {
              return h('tr', {}, [
                h('td', {}, u.email),
                h('td.mono.small', {}, u.user_id),
                h('td', {}, u.authority === 'cobuilder' ? h('span.badge.info', {}, '共建者') : h('span.badge', {}, '基础')),
                h('td', {}, h('span.badge', { class: u.role === 'admin' ? 'danger' : '' }, u.role === 'admin' ? '管理员' : '用户')),
                h('td.num', {}, String(u.credit_balance)),
                h('td', {}, u.registered_via === 'invite' ? '邀请码' : '公开注册'),
                h('td', {}, h('div.row.tight', {}, [
                  h('button.small', { onclick: function () { location.hash = '#/users/' + u.user_id; } }, '详情'),
                  h('button.small', { onclick: function () { grantDialog(u); } }, '赠送积分'),
                  h('button.small', {
                    onclick: function () { roleDialog(u); },
                  }, u.role === 'admin' ? '降为普通' : '升为管理员'),
                ])),
              ]);
            })),
          ]) : h('div.table-empty', {}, '没有匹配的用户'));
        })
        .catch(showError);
    }

    function grantDialog(user) {
      var amount = h('input', { type: 'number', value: '30', min: '1' });
      var reason = h('input', { type: 'text', placeholder: '如：内测赠送' });
      var dlg = h('dialog');
      dlg.appendChild(h('div.dlg-head', {}, '赠送积分 — ' + user.email));
      dlg.appendChild(h('div.dlg-body', {}, [
        h('div.banner.warn', {}, '赠送会写审计，单次与单日有上限（05 §2.4）。'),
        h('label.field', {}, [h('span', {}, '数量'), amount]),
        h('label.field', {}, [h('span', {}, '原因'), reason]),
      ]));
      dlg.appendChild(h('div.dlg-foot', {}, [
        h('button', { onclick: function () { dlg.close(); } }, '取消'),
        h('button.primary', {
          onclick: function () {
            dlg.close();
            request('POST', '/admin/v1/credits/grant', {
              user_id: user.user_id, delta: Number(amount.value), reason: reason.value,
            }).then(function (res) {
              toast(user.email + ' 余额 → ' + res.credit_balance, 'ok');
              load();
            }).catch(showError);
          },
        }, '确认赠送'),
      ]));
      dlg.addEventListener('close', function () { dlg.remove(); });
      document.body.appendChild(dlg);
      dlg.showModal();
    }

    function roleDialog(user) {
      var next = user.role === 'admin' ? 'user' : 'admin';
      ui.confirmDialog({
        title: next === 'admin' ? '升为管理员' : '降为普通用户',
        message: next === 'admin'
          ? '该账号将可以访问 /admin/v1/*，包括用户与计费数据。请确认。'
          : '该账号将立即失去管理端访问权限。请确认。',
        okLabel: '确认',
        danger: next !== 'admin',
      }).then(function (ok) {
        if (!ok) return;
        request('PATCH', '/admin/v1/users/' + user.user_id + '/role', { role: next })
          .then(function () {
            toast('角色已更新并记审计', 'ok');
            load();
          })
          .catch(showError);
      });
    }

    ui.mount(outlet, page('用户', '余额、等级、角色与注册方式', [
      h('div.card', {}, [
        h('div.row', {}, [
          search,
          h('button.primary', { onclick: load }, '搜索'),
        ]),
        h('p.small.faint', { style: { marginTop: '8px' } },
          '列表、赠送积分与改角色均已由服务端提供（D-5 / D-12 / D-13），本页演示版用页面内 mock 应答。'),
      ]),
      h('div.card.flush', {}, listSlot),
    ]));

    load();
  }

  function userDetailView(outlet, ctx) {
    var id = ctx.params[0];
    ui.mount(outlet, page('用户', id, h('div.card', {}, '加载中…')));
    Promise.all([
      request('GET', '/admin/v1/users/' + encodeURIComponent(id)),
      // 05 §2.4：详情页只列该用户的条目。不带 user_id 会把全站条目列进来。
      request('GET', '/admin/v1/items?user_id=' + encodeURIComponent(id) + '&limit=50'),
    ]).then(function (res) {
      var u = res[0];
      var items = res[1].items;
      ui.mount(outlet, page(u.email, 'user_id ' + u.user_id, [
        h('div.row', { style: { marginBottom: '10px' } },
          h('button.small', { onclick: function () { location.hash = '#/users'; } }, '返回列表')),
        h('div.grid.cols-4', { style: { marginBottom: '14px' } }, [
          stat('余额', u.credit_balance),
          stat('等级', u.authority === 'cobuilder' ? '共建者' : '基础'),
          stat('角色', u.role),
          stat('状态', u.status),
        ]),
        h('div.card', {}, [
          h('h2', {}, '基本信息'),
          h('table', {}, h('tbody', {}, [
            h('tr', {}, [h('th', {}, '注册方式'), h('td', {}, u.registered_via === 'invite' ? '邀请码' : '公开注册')]),
            h('tr', {}, [h('th', {}, '注册时间'), h('td', {}, ui.fmtTime(u.created_at))]),
            h('tr', {}, [h('th', {}, '内部 ID'), h('td.mono', {}, String((u.detail && u.detail.internal_id) || '—'))]),
          ])),
        ]),
        h('div.card.flush', {}, [
          h('div.card-head', {}, [h('h2', {}, '最近条目')]),
          h('table', {}, [
            h('thead', {}, h('tr', {}, [h('th', {}, 'Fact ID'), h('th', {}, '陈述'), h('th', {}, '状态'), h('th', {}, '采纳')])),
            h('tbody', {}, items.slice(0, 8).map(function (it) {
              return h('tr', { style: { cursor: 'pointer' }, onclick: function () { location.hash = '#/items/' + it.item_id; } }, [
                h('td.mono', {}, it.fact_id),
                h('td', {}, h('div', { style: { maxWidth: '360px' } }, it.claim_text || '—')),
                h('td', {}, h('span.badge', {}, it.status)),
                h('td', {}, ui.adoptionBadge(it.adoption_status)),
              ]);
            })),
          ]),
        ]),
      ]));
    }).catch(showError);
  }

  // ---- Audit（05 §2.1 审计） ---------------------------------------------

  function auditView(outlet) {
    // 动作字典来自 `GET /admin/v1/audit` 的 `actions`（库里的 distinct 值），
    // 不再在前端写死一份：新增动作时这里不会悄悄漏掉。
    var action = h('select', { style: { width: 'auto' } }, [h('option', { value: '' }, '全部动作')]);
    var actor = h('input', { type: 'text', placeholder: '操作人 ID' });
    var listSlot = h('div', {}, '加载中…');
    var actionsLoaded = false;

    function fillActions(actions) {
      if (actionsLoaded || !Array.isArray(actions)) return;
      actionsLoaded = true;
      actions.forEach(function (a) {
        action.appendChild(h('option', { value: a }, a));
      });
    }

    function load() {
      var params = [];
      if (action.value) params.push('action=' + action.value);
      if (actor.value.trim()) params.push('actor=' + encodeURIComponent(actor.value.trim()));
      return request('GET', '/admin/v1/audit' + (params.length ? '?' + params.join('&') : ''))
        .then(function (data) {
          fillActions(data.actions);
          ui.mount(listSlot, data.entries.length ? h('table', {}, [
            h('thead', {}, h('tr', {}, [
              h('th', {}, '时间'), h('th', {}, '操作人'), h('th', {}, '动作'),
              h('th', {}, '目标'), h('th', {}, '详情'),
            ])),
            h('tbody', {}, data.entries.map(function (a) {
              return h('tr', {}, [
                h('td.small.nowrap', {}, ui.fmtTime(a.created_at)),
                h('td', {}, [h('span.chip', {}, a.actor_type), ' ', h('span.mono.small', {}, a.actor_id)]),
                h('td', {}, h('span.badge.info', {}, a.action)),
                h('td.mono.small', {}, a.target),
                h('td.mono.small', {}, h('div', { style: { maxWidth: '380px', wordBreak: 'break-all' } }, a.detail_json)),
              ]);
            })),
          ]) : h('div.table-empty', {}, '没有匹配的审计记录'));
        })
        .catch(showError);
    }

    ui.mount(outlet, page('审计日志', '人工编辑、升级、赠送、改角色都应留痕（05 §2.8）', [
      h('div.card', {}, [
        h('div.row', {}, [
          action, actor,
          h('button.primary', { onclick: load }, '查询'),
        ]),
        h('p.small.faint', { style: { marginTop: '8px' } },
          '审计检索覆盖人工编辑、升级、赠送、改角色与 key 操作。'),
      ]),
      h('div.card.flush', {}, listSlot),
    ]));

    load();
  }

  // ---- Prompts（07、05 §2.6） --------------------------------------------

  function promptsView(outlet) {
    ui.mount(outlet, page('提示词（只读）', '只做预览；编辑 / 灰度 / 回滚不在范围内（05 §2.6）', h('div.card', {}, '加载中…')));
    request('GET', '/admin/v1/prompts').then(function (data) {
      ui.mount(outlet, page('提示词（只读）', '只做预览；编辑 / 灰度 / 回滚不在范围内', [
        h('div.banner.warn', {}, '提示词文本本身不在本演示中展示：契约 06 §5 禁止任何前端包含提示词内容，管理端预览属于例外，需按服务端接口实际返回渲染。'),
        h('div.card.flush', {}, [
          h('div.card-head', {}, [h('h2', {}, '默认区块（8 个）')]),
          h('table', {}, [
            h('thead', {}, h('tr', {}, [h('th', {}, '区块'), h('th', {}, '标题'), h('th.num', {}, '字符数'), h('th', {}, '版本')])),
            h('tbody', {}, data.blocks.map(function (b) {
              return h('tr', {}, [
                h('td.mono', {}, b.key),
                h('td', {}, b.title),
                h('td.num', {}, ui.fmtNum(b.chars)),
                h('td.mono.small', {}, b.version),
              ]);
            })),
          ]),
        ]),
        h('div.card', {}, [
          h('h2', {}, '拼装顺序预览'),
          h('p.small.faint', {}, '按档位拼装；这里只显示区块顺序，不显示内容。'),
          h('table', {}, [
            h('thead', {}, h('tr', {}, [h('th', {}, '档位'), h('th', {}, '拼装顺序')])),
            h('tbody', {}, ['full', 'norm', 'lite'].map(function (k) {
              return h('tr', {}, [h('td', {}, ui.rigorLabel(k)), h('td.small.mono', {}, data.assemblies[k])]);
            })),
          ]),
        ]),
        h('div.card', {}, [
          h('h2', {}, '版本列表'),
          h('table', {}, [
            h('thead', {}, h('tr', {}, [h('th', {}, '版本'), h('th', {}, '状态'), h('th', {}, '创建人'), h('th', {}, '创建时间')])),
            h('tbody', {}, data.versions.map(function (v) {
              return h('tr', {}, [
                h('td.mono.small', {}, v.version),
                h('td', {}, h('span.badge', { class: v.status === 'active' ? 'ok' : '' }, v.status === 'active' ? '生效中' : '已归档')),
                h('td', {}, v.created_by),
                h('td.small', {}, ui.fmtTime(v.created_at)),
              ]);
            })),
          ]),
        ]),
      ]));
    }).catch(showError);
  }

  // ---- Route inventory: the interface list and its boundary -------------

  var GAPS = [
    ['D-1', 'PATCH /me/preferences', '用户站低额度预警设置', '已实现（2026-11-06）'],
    ['D-2', 'GET /me 增加 role', '管理端登录后判定管理员', '已实现（2026-11-06）'],
    ['D-3', 'DELETE /keys/{id} 物理删除', 'PATCH 禁用 / DELETE 删除（Q12）', '已实现（2026-11-06）'],
    ['D-4', 'GET /credits/ledger?from=&to=', '消费明细时间筛选', '已实现（2026-11-06）'],
    ['D-5', 'GET /admin/v1/users', '用户列表与筛选', '已实现（2026-11-06）'],
    ['D-6', 'GET /admin/v1/items', '条目列表与筛选', '已实现（2026-11-06）'],
    ['D-7', 'GET /admin/v1/audit', '审计检索', '已实现（2026-11-06）'],
    ['D-8', 'GET /admin/v1/billing', '计费概览', '已实现（2026-11-06）'],
    ['D-9', 'GET /admin/v1/providers', '模型与成本聚合', '已实现（2026-11-06）'],
    ['D-9b', 'GET /admin/v1/tool-usage · tool-calls', '工具用量与成本拆分', '已实现（2026-10-24）'],
    ['D-10', 'GET /admin/v1/quota', '额度水位', '已实现（2026-11-06）'],
    ['D-11', 'GET /admin/v1/prompts', '提示词只读', '已实现（2026-11-06）'],
    ['D-12', 'POST /admin/v1/credits/grant', '赠送积分', '已实现（2026-11-06）'],
    ['D-13', 'PATCH /admin/v1/users/{id}/role', '修改角色（取代 CLI）', '已实现（2026-11-06）'],
  ];

  function gapsView(outlet) {
    ui.mount(outlet, page('接口清单', '服务端接口与边界说明', [
      h('div.card.flush', {}, h('table', {}, [
        h('thead', {}, h('tr', {}, [h('th', {}, '#'), h('th', {}, '接口'), h('th', {}, '用途'), h('th', {}, '状态')])),
        h('tbody', {}, GAPS.map(function (g) {
          return h('tr', {}, [
            h('td.mono', {}, g[0]),
            h('td.mono.small', {}, g[1]),
            h('td', {}, g[2]),
            h('td', {}, h('span.badge', {
              class: g[3].indexOf('已实现') === 0 ? 'ok' : g[3] === '未实现' ? 'warn' : g[3] === '待决议' ? 'danger' : '',
            }, g[3])),
          ]);
        })),
      ])),
      h('div.card', {}, [
        h('h2', {}, '边界说明'),
        h('ul.small.muted', {}, [
          h('li', {}, '管理端可以显示 argument / provider / prompt_version / detail；用户端一律不出现（B5、06 §5）。'),
          h('li', {}, '管理端不显示提示词正文：契约规定任何前端都不含提示词，管理预览需服务端专门返回。'),
          h('li', {}, '写操作（赠送、改角色）需要二次确认并写审计。'),
        ]),
      ]),
    ]));
  }

  // ---- Errors / router ----------------------------------------------------

  function showError(err) {
    if (!err) return;
    if (err.status === 401) {
      client.clearSession();
      location.hash = '#/login';
      render();
      return;
    }
    if (err.code === 'E_FORBIDDEN') {
      location.hash = '#/forbidden';
      render();
      return;
    }
    if (err.code === 'E_NETWORK') {
      toast('连不上后端（' + client.config().baseUrl + '）。切回演示模式可用 ?api=demo。', 'error');
      return;
    }
    toast((err.code ? err.code + ' · ' : '') + err.message, 'error');
  }

  function render() {
    var authed = !!token();
    var me = session.get('me', null);
    var hash = location.hash || '#/dashboard';

    if (!authed) {
      var guest = h('div');
      ui.mount(root, guest);
      if (hash !== '#/login' && hash !== '#/forbidden') { location.hash = '#/login'; return; }
      if (hash === '#/forbidden') forbiddenView(guest);
      else loginView(guest);
      return;
    }
    if (app.me === null && me) app.me = me;
    if (me && me.role !== 'admin') {
      var blocked = h('div');
      ui.mount(root, blocked);
      forbiddenView(blocked);
      return;
    }

    var outlet = h('div');
    ui.mount(root, shell(hash, outlet));
    dispatch(outlet);
  }

  function dispatch(outlet) {
    var hash = location.hash || '#/dashboard';
    var path = hash.split('?')[0];
    var query = new URLSearchParams(hash.split('?')[1] || '');
    var m;
    if (path === '#/dashboard') return dashboardView(outlet, { query: query });
    if (path === '#/tools') return toolsView(outlet, { query: query });
    if (path === '#/items') return itemsView(outlet, { query: query });
    if ((m = /^#\/items\/(.+)$/.exec(path))) return itemDetailView(outlet, { params: [m[1]], query: query });
    if (path === '#/users') return usersView(outlet, { query: query });
    if ((m = /^#\/users\/(.+)$/.exec(path))) return userDetailView(outlet, { params: [m[1]], query: query });
    if (path === '#/audit') return auditView(outlet, { query: query });
    if (path === '#/prompts') return promptsView(outlet, { query: query });
    if (path === '#/gaps') return gapsView(outlet, { query: query });
    if (path === '#/forbidden') return forbiddenView(outlet);
    location.hash = '#/dashboard';
  }

  window.addEventListener('hashchange', function () { render(); });
  window.addEventListener('DOMContentLoaded', function () {
    if (!token() && (!location.hash || location.hash === '#/')) location.hash = '#/login';
    render();
  });

  window.MSFVAdminApp = { render: render, request: request, mock: mock };
})();
