/**
 * 用户站。
 *
 * 没有构建步骤、没有依赖：打开 `web/user/index.html` 即可运行。
 *
 * 数据来源由 `web/shared/api/client.js` 决定（ALPHA-PLAN H-1）：默认 demo，
 * 请求由页面内 mock 应答、不发出网络请求；加上 `?api=live` 或把
 * `<body data-msfv-mode="live">` 打开后，同一个 `request()` 会打到真实后端，
 * 地址用 `?apiBase=http://127.0.0.1:18080` 指定。
 *
 * 页面职责按 05 §1：账号、Key、积分、任务与条目、用户手册。
 * 契约边界（B2/B5/B8、05 §1.6 用户态映射）在渲染层强制执行，而不是靠
 * 后端保证 —— 这样静态页本身就能用来复核「用户看到了什么」。
 */
(function () {
  'use strict';

  var S = MSFV.scenario;
  var ui = MSFV.ui;
  var h = ui.h;

  var toasts = document.getElementById('toasts');
  var root = document.getElementById('root');
  var session = ui.store('user');
  var mock = MSFV.api.install({
    log: function (line) { if (window.console) console.debug('[mock] ' + line); },
  });
  var client = MSFV.client;
  client.configure({ session: session, mock: mock });
  var app = { balance: null, me: null };

  // ---- Request helpers ----------------------------------------------------

  function auth() {
    return client.config();
  }

  function token() {
    return client.token();
  }

  /**
   * Every user-side call goes through the shared client: it injects the bearer
   * token, refreshes once on 401, and gives both modes the same error object.
   */
  function request(method, path, body) {
    return client.request(method, path, body);
  }

  function toast(msg, tone) { ui.toast(toasts, msg, tone); }

  function refreshMe() {
    if (!token()) return Promise.resolve(null);
    return request('GET', '/me').then(function (me) {
      app.me = me;
      session.set('me', me);
      return me;
    }).catch(function () { return null; });
  }

  function refreshBalance() {
    if (!token()) return Promise.resolve(null);
    return request('GET', '/credits/balance').then(function (b) {
      app.balance = b;
      paintBalance();
      return b;
    }).catch(function () { return null; });
  }

  function paintBalance() {
    var slot = document.getElementById('balance-slot');
    if (!slot) return;
    ui.mount(slot, app.balance ? balanceWidget(app.balance) : h('span.faint.small', {}, '余额 —'));
  }

  function balanceWidget(b) {
    var tone = b.low_level === 'critical' ? 'danger' : b.low_level === 'warn' ? 'warn' : '';
    return h('a.chip', {
      href: '#/credits', title: '余额 ' + b.balance + ' 积分（点击查看流水）',
      class: tone ? 'badge ' + tone : '',
      style: { textDecoration: 'none' },
    }, [
      h('span', {}, '积分'),
      h('strong', {}, String(b.balance)),
      b.low_level !== 'none'
        ? h('span.small', {}, b.low_level === 'critical' ? '不足一条' : '偏低')
        : null,
    ]);
  }

  // ---- Shell --------------------------------------------------------------

  var NAV = [
    { group: '工作', items: [
      { href: '#/tasks', label: '任务与条目' },
      { href: '#/keys', label: '应用 Key' },
    ] },
    { group: '账户', items: [
      { href: '#/credits', label: '积分与流水' },
      { href: '#/settings', label: '账号设置' },
    ] },
    { group: '文档', items: [
      { href: '#/manual', label: '用户手册' },
    ] },
  ];

  function shell(active, content) {
    var me = app.me || session.get('me', null) || { authority: 'cobuilder', rigors: S.RIGORS.cobuilder, user_id: 'u_DEMO0001' };
    return h('div.app', {}, [
      demoBar(),
      h('header.topbar', {}, [
        h('span.brand', {}, '多源事实核验'),
        h('span.faint.small', {}, '用户站'),
        h('span.spacer'),
        h('span#balance-slot'),
        h('span.chip', { title: me.user_id }, [
          me.authority === 'cobuilder' ? '共建者' : '基础账号',
        ]),
        h('button.small.ghost', {
          onclick: function () {
            session.remove('session');
            session.remove('me');
            location.hash = '#/login';
            location.reload();
          },
        }, '登出'),
      ]),
      h('div.layout', {}, [
        h('aside.sidebar', {}, NAV.map(function (group) {
          return h('div', {}, [
            h('div.group-label', {}, group.group),
            group.items.map(function (it) {
              return h('a', {
                href: it.href,
                class: active.indexOf(it.href) === 0 ? 'active' : '',
              }, it.label);
            }),
          ]);
        }).concat([
          h('div.group-label', {}, '调试'),
          h('a', { href: '#/debug' }, '契约覆盖'),
        ])),
        h('main.main', {}, content),
      ]),
    ]);
  }

  function demoBar() {
    var cfg = client.config();
    if (!cfg.live) {
      return h('div.demo-bar', {}, [
        h('strong', {}, '演示模式'),
        h('span.hint', {}, '请求由页面内 mock 应答，不连接后端；数据来自 server/testdata/contracts。'),
        h('span.spacer'),
        h('button.small', {
          onclick: function () {
            mock.reset();
            app.balance = null;
            toast('演示数据已重置');
            render();
          },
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

  // ---- Login / register (05 §1.2) -----------------------------------------

  function loginView(outlet) {
    var err = h('div.form-error', { style: { display: 'none' } });
    var email = h('input', { type: 'email', value: 'invitee@example.com', autocomplete: 'username' });
    var password = h('input', { type: 'password', value: 'Passw0rd!2026', autocomplete: 'current-password' });

    var submit = function (e) {
      e.preventDefault();
      err.style.display = 'none';
      request('POST', '/auth/login', { email: email.value, password: password.value })
        .then(function (res) {
          session.set('session', res);
          return refreshMe();
        })
        .then(function () {
          location.hash = '#/tasks';
          render();
        })
        .catch(function (e2) {
          err.textContent = e2.code ? e2.code + ' · ' + e2.message : e2.message;
          err.style.display = 'block';
        });
    };

    ui.mount(outlet, h('div.login-shell', {}, [
      h('form.card.login-card', { onsubmit: submit }, [
        h('h1', { style: { marginBottom: '6px' } }, '登录'),
        h('p.lead', {}, '静态演示：账号已预置，直接登录即可。'),
        err,
        h('label.field', {}, [h('span', {}, '邮箱'), email]),
        h('label.field', {}, [h('span', {}, '密码'), password]),
        h('button.primary', { type: 'submit', style: { width: '100%' } }, '登录'),
        h('hr.hr'),
        h('p.small.muted', {}, [
          '还没有账号？',
          h('a', { href: '#/register' }, '注册'),
          '（公开注册关闭时须填邀请码，演示码 ',
          h('code', {}, 'INV-DEMO'),
          '）',
        ]),
      ]),
    ]));
  }

  function registerView(outlet) {
    var policy = null;
    var err = h('div.form-error', { style: { display: 'none' } });
    var formSlot = h('div', {}, h('p.faint.small', {}, '正在读取注册策略…'));

    request('GET', '/auth/signup-policy').then(function (p) {
      policy = p;
      var email = h('input', { type: 'email', placeholder: 'you@example.com' });
      var password = h('input', { type: 'password', placeholder: '至少 8 位' });
      var invite = h('input', { type: 'text', placeholder: policy.require_invite_code ? '必填' : '可选，填写后升级为共建者' });

      var submit = function (e) {
        e.preventDefault();
        err.style.display = 'none';
        request('POST', '/auth/register', {
          email: email.value, password: password.value,
          invite_code: invite.value.trim(),
        }).then(function (res) {
          session.set('session', res);
          return refreshMe();
        }).then(function () {
          location.hash = '#/tasks';
          render();
        }).catch(function (e2) {
          err.textContent = e2.code ? e2.code + ' · ' + e2.message : e2.message;
          err.style.display = 'block';
        });
      };

      ui.mount(formSlot, h('form', { onsubmit: submit }, [
        h('div.banner', { class: policy.public_signup_enabled ? 'info' : 'warn' }, [
          policy.public_signup_enabled
            ? '当前为公开注册：不填邀请码得到基础账号（不可用简洁档）。'
            : '当前为冷启动：必须填写有效邀请码，注册后即为共建者。',
        ]),
        err,
        h('label.field', {}, [h('span', {}, '邮箱'), email]),
        h('label.field', {}, [h('span', {}, '密码'), password]),
        h('label.field', {}, [h('span', {}, '邀请码'), invite]),
        h('button.primary', { type: 'submit', style: { width: '100%' } }, '注册'),
        h('p.small.faint', { style: { marginTop: '10px' } }, '演示邀请码：INV-DEMO'),
      ]));
    });

    ui.mount(outlet, h('div.login-shell', {}, [
      h('div.card.login-card', {}, [
        h('h1', { style: { marginBottom: '6px' } }, '注册'),
        h('p.lead', {}, '注册页先调用 GET /auth/signup-policy 决定是否要求邀请码（05 §1.2）。'),
        formSlot,
        h('hr.hr'),
        h('p.small.muted', {}, ['已有账号？', h('a', { href: '#/login' }, '去登录')]),
      ]),
    ]));
  }

  // ---- Keys (05 §1.3) -----------------------------------------------------

  function keysView(outlet) {
    ui.mount(outlet, page('应用 Key', '完整 key 只在创建时展示一次', h('div.card', {}, '加载中…')));
    request('GET', '/keys').then(function (data) {
      var cards = h('div.card.flush', {}, [
        h('div.card-head', {}, [
          h('h2', {}, 'Key 列表'),
          h('span.spacer'),
          h('button.primary.small', { onclick: createKey }, '创建 Key'),
        ]),
        data.keys.length ? h('table', {}, [
          h('thead', {}, h('tr', {}, [
            h('th', {}, '前缀'), h('th', {}, '备注'), h('th', {}, '状态'),
            h('th', {}, '创建时间'), h('th', {}, '最近使用'), h('th', {}, ''),
          ])),
          h('tbody', {}, data.keys.map(function (k) {
            return h('tr', {}, [
              h('td.mono', {}, k.key_prefix),
              h('td', {}, k.note || h('span.faint', {}, '—')),
              h('td', {}, h('span.badge', { class: k.status === 'active' ? 'ok' : '' },
                k.status === 'active' ? '启用' : '已禁用')),
              h('td.small', {}, ui.fmtTime(k.created_at)),
              h('td.small', {}, k.last_used_at ? ui.relTime(k.last_used_at) : h('span.faint', {}, '从未')),
              h('td', {}, h('div.row.tight', {}, [
                k.status === 'active' ? h('button.small', { onclick: function () { disableKey(k); } }, '禁用') : null,
                h('button.small.danger', { onclick: function () { deleteKey(k); } }, '删除'),
              ])),
            ]);
          })),
        ]) : h('div.table-empty', {}, '还没有 Key。创建后把它填进浏览器拓展的配置区。'),
      ]);
      ui.mount(outlet, page('应用 Key', '完整 key 只在创建时展示一次；此后只显示前缀', [
        quotaNote(),
        cards,
        h('div.card', {}, [
          h('h3', {}, 'Key 的能力边界（05 §1.3）'),
          h('p.small.muted', {}, '可以提交核查、拉取条目、提交反馈、上传 xlsx、拉取导出数据；不能充值、改密或创建子 key。'),
          h('p.small.muted', {}, '作业人员与普通用户使用同一套 key（B1：不隔离 To C 与作业）。'),
        ]),
      ]));
    }).catch(showError);

    function createKey() {
      var note = h('input', { type: 'text', placeholder: '如：工作机' });
      var dlg = h('dialog');
      dlg.appendChild(h('div.dlg-head', {}, '创建 Key'));
      dlg.appendChild(h('div.dlg-body', {}, [
        h('label.field', {}, [h('span', {}, '备注（可选）'), note]),
      ]));
      dlg.appendChild(h('div.dlg-foot', {}, [
        h('button', { onclick: function () { dlg.close(); } }, '取消'),
        h('button.primary', {
          onclick: function () {
            dlg.close();
            request('POST', '/keys', { note: note.value }).then(showNewKey).catch(showError);
          },
        }, '创建'),
      ]));
      document.body.appendChild(dlg);
      dlg.showModal();
      setTimeout(function () { note.focus(); }, 20);
    }

    function showNewKey(created) {
      // 05 §1.3: this is the only time the full key exists in the UI.
      var copy = h('button.primary', {
        onclick: function () {
          if (navigator.clipboard) navigator.clipboard.writeText(created.key);
          toast('已复制到剪贴板', 'ok');
        },
      }, '复制完整 key');
      var dlg = h('dialog');
      dlg.appendChild(h('div.dlg-head', {}, 'Key 已创建 — 只显示这一次'));
      dlg.appendChild(h('div.dlg-body', {}, [
        h('div.banner.warn', {}, '关闭本窗口后将无法再次查看完整 key。请立即复制并妥善保存。'),
        h('pre', {
          style: {
            background: 'var(--surface-2)', padding: '10px', borderRadius: 'var(--radius-sm)',
            overflowX: 'auto', wordBreak: 'break-all', whiteSpace: 'pre-wrap',
          },
        }, created.key),
        h('p.small.faint', {}, '前缀：' + created.key_prefix + ' · 备注：' + (created.note || '—')),
      ]));
      dlg.appendChild(h('div.dlg-foot', {}, [
        copy,
        h('button', {
          onclick: function () {
            dlg.close();
            render();
          },
        }, '我已保存'),
      ]));
      dlg.addEventListener('close', function () { dlg.remove(); render(); });
      document.body.appendChild(dlg);
      dlg.showModal();
    }

    function disableKey(k) {
      ui.confirmDialog({
        title: '禁用 Key',
        message: '禁用后该 key 立即失效，拓展需要重新配置。确定禁用 ' + k.key_prefix + '？',
        okLabel: '禁用',
      }).then(function (ok) {
        if (!ok) return;
        // Q12 / D-3：禁用走 PATCH（可恢复的日常操作），删除才是 DELETE。
        request('PATCH', '/keys/' + k.id, { status: 'disabled' }).then(function () {
          toast('已禁用', 'ok');
          render();
        }).catch(showError);
      });
    }

    function deleteKey(k) {
      ui.confirmDialog({
        title: '删除 Key（物理删除）',
        message: '删除不可恢复：该 key 立即失效且无法再查看。只想临时停用请用「禁用」。',
        okLabel: '删除',
      }).then(function (ok) {
        if (!ok) return;
        request('DELETE', '/keys/' + k.id).then(function () {
          toast('已删除', 'ok');
          render();
        }).catch(showError);
      });
    }
  }

  function quotaNote() {
    if (!app.balance) return null;
    if (app.balance.low_level === 'none') return null;
    var critical = app.balance.low_level === 'critical';
    return h('div.banner', { class: critical ? 'danger' : 'warn' }, [
      h('strong', {}, critical ? '额度严重不足' : '额度偏低'),
      h('span', {}, '当前余额 ' + app.balance.balance + '，预计可完成 ' +
        app.balance.estimated_remaining_items + ' 条。'),
      h('span.spacer'),
      h('a', { href: '#/credits' }, '去充值'),
    ]);
  }

  // ---- Credits (05 §1.5) --------------------------------------------------

  var LEDGER_TYPES = [
    { value: '', label: '全部' },
    { value: 'consume', label: '消费' },
    { value: 'recharge', label: '充值' },
    { value: 'grant', label: '赠送' },
    { value: 'refund', label: '退款' },
  ];

  function creditsView(outlet) {
    var state = { type: session.get('ledgerType', ''), from: '', to: '' };
    var listSlot = h('div', {}, '加载中…');

    function loadLedger() {
      var q = [];
      if (state.type) q.push('type=' + encodeURIComponent(state.type));
      if (state.from) q.push('from=' + encodeURIComponent(state.from));
      if (state.to) q.push('to=' + encodeURIComponent(state.to));
      return request('GET', '/credits/ledger' + (q.length ? '?' + q.join('&') : ''))
        .then(function (data) {
          ui.mount(listSlot, data.entries.length ? h('table', {}, [
            h('thead', {}, h('tr', {}, [
              h('th', {}, '时间'), h('th', {}, '类型'), h('th.num', {}, '数量'),
              h('th.num', {}, '余额'), h('th', {}, '关联对象'), h('th', {}, '备注'),
            ])),
            h('tbody', {}, data.entries.map(function (e) {
              return h('tr', {}, [
                h('td.small.nowrap', {}, ui.fmtTime(e.created_at)),
                h('td', {}, typeBadge(e.type)),
                h('td.num', {}, h('span', { class: e.delta < 0 ? 'auth false' : 'auth true' },
                  (e.delta > 0 ? '+' : '') + e.delta)),
                h('td.num', {}, String(e.balance_after)),
                h('td.mono.small', {}, e.ref_id || '—'),
                h('td.small.muted', {}, e.note || ''),
              ]);
            })),
          ]) : h('div.table-empty', {}, '该条件下没有流水'));
        })
        .catch(showError);
    }

    ui.mount(outlet, page('积分与流水', '余额与预警级别由服务端计算，前端只负责展示（05 §1.5）', [
      h('div', { id: 'credits-top' }, '加载中…'),
      h('div.card.flush', {}, [
        h('div.card-head', {}, [
          h('h2', {}, '流水'),
          h('span.spacer'),
          h('label.small.muted', {}, [
            '类型 ',
            h('select', {
              style: { width: 'auto', display: 'inline-block' },
              onchange: function (e) {
                state.type = e.target.value;
                session.set('ledgerType', state.type);
                loadLedger();
              },
            }, LEDGER_TYPES.map(function (t) {
              return h('option', { value: t.value, selected: t.value === state.type }, t.label);
            })),
          ]),
          h('label.small.muted', {}, ['从 ', h('input', {
            type: 'date', style: { width: 'auto', display: 'inline-block' },
            onchange: function (e) { state.from = e.target.value; loadLedger(); },
          })]),
          h('label.small.muted', {}, ['到 ', h('input', {
            type: 'date', style: { width: 'auto', display: 'inline-block' },
            onchange: function (e) { state.to = e.target.value; loadLedger(); },
          })]),
        ]),
        h('div', { id: 'ledger-list' }, listSlot),
      ]),
      rechargeCard(),
    ]));

    loadLedger();
    refreshBalance().then(paintCredits);

    function paintCredits() {
      var top = document.getElementById('credits-top');
      if (!top) return;
      var b = app.balance;
      if (!b) { ui.mount(top, h('div.card', {}, '无法读取余额')); return; }
      var level = b.low_level === 'critical' ? 'danger' : b.low_level === 'warn' ? 'warn' : '';
      ui.mount(top, [
        h('div.grid.cols-3', {}, [
          h('div.stat', {}, [
            h('div.label', {}, '当前余额'),
            h('div.value', {}, String(b.balance)),
            h('div.hint', {}, '积分'),
          ]),
          h('div.stat', {}, [
            h('div.label', {}, '预警级别'),
            h('div.value', {}, h('span.badge', { class: level },
              b.low_level === 'none' ? '正常' : b.low_level === 'warn' ? '提醒' : '严重')),
            h('div.hint', {}, '提醒阈值 ' + b.thresholds.warn + ' · 严重阈值 < ' + b.thresholds.critical_estimated),
          ]),
          h('div.stat', {}, [
            h('div.label', {}, '预计可完成条目'),
            h('div.value', {}, String(b.estimated_remaining_items)),
            h('div.hint', {}, '按默认档位单价整除'),
          ]),
        ]),
        level ? h('div.banner', { class: level, style: { marginTop: '12px' } }, [
          h('span', {}, b.low_level === 'critical'
            ? '余额不足一条核查，任务将被暂停。'
            : '余额偏低，任务可能中断。'),
          h('span.spacer'),
          h('a', { href: '#/credits' }, '充值'),
        ]) : null,
      ]);
    }
  }

  function typeBadge(type) {
    var map = {
      consume: { label: '消费', tone: '' },
      recharge: { label: '充值', tone: 'ok' },
      grant: { label: '赠送', tone: 'info' },
      refund: { label: '退款', tone: 'warn' },
    };
    var m = map[type] || { label: type, tone: '' };
    return h('span.badge', { class: m.tone }, m.label);
  }

  function rechargeCard() {
    return h('div.card', {}, [
      h('h2', {}, '充值'),
      h('p.muted.small', {}, '当前不开放支付：按钮会调用 POST /credits/recharge，并展示服务端返回的占位错误。'),
      h('div.row', {}, [
        h('button', {
          onclick: function () {
            request('POST', '/credits/recharge', { amount: 50 })
              .then(function () { toast('意外成功', 'ok'); })
              .catch(function (e) {
                toast((e.code || '') + ' · ' + e.message, 'error');
              });
          },
        }, '去充值'),
      ]),
    ]);
  }

  // ---- Tasks (05 §1.6) ----------------------------------------------------

  function tasksView(outlet, ctx) {
    var filters = ctx.query || new URLSearchParams();
    var stateFilter = filters.get('state') || '';

    ui.mount(outlet, page('任务与条目', '状态按用户态展示，内部状态不下发（05 §1.6）', h('div', {}, '加载中…')));

    request('GET', '/tasks?limit=50').then(function (data) {
      var details = data.tasks.map(function (t) {
        return request('GET', '/tasks/' + encodeURIComponent(t.task_id)).catch(function () { return t; });
      });
      return Promise.all(details).then(function (full) { return { list: data.tasks, full: full }; });
    }).then(function (res) {
      var tasks = res.full;
      var rows = tasks.filter(function (t) {
        if (!stateFilter) return true;
        return taskStateMatches(t, stateFilter);
      });
      ui.mount(outlet, page('任务与条目', '共 ' + tasks.length + ' 个任务', [
        quotaNote(),
        h('div.row', { style: { marginBottom: '10px' } }, [
          h('span.small.muted', {}, '筛选：'),
          h('div.segmented', {}, [
            { v: '', l: '全部' }, { v: 'processing', l: '处理中' },
            { v: 'pending', l: '待处理' }, { v: 'done', l: '已完成' },
          ].map(function (opt) {
            return h('button', {
              class: stateFilter === opt.v ? 'on' : '',
              onclick: function () { location.hash = '#/tasks' + (opt.v ? '?state=' + opt.v : ''); },
            }, opt.l);
          })),
          h('span.spacer'),
          h('a.btn', { href: '#/upload' }, '上传 xlsx'),
        ]),
        rows.length ? h('div.card.flush', {}, h('table', {}, [
          h('thead', {}, h('tr', {}, [
            h('th', {}, '外部任务'), h('th', {}, '来源'), h('th', {}, '状态'),
            h('th', {}, '档位'), h('th', {}, '进度'), h('th.num', {}, '条目'),
            h('th', {}, '失败/待处理'), h('th', {}, '更新'),
          ])),
          h('tbody', {}, rows.map(function (t) {
            var risk = taskMoneyRisk(t);
            return h('tr', { style: { cursor: 'pointer' }, onclick: function () { location.hash = '#/tasks/' + t.task_id; } }, [
              h('td', {}, [
                h('div.mono', {}, t.external_task_id || t.task_id),
                risk ? h('span.badge.warn', { style: { marginTop: '3px' } }, '可能中断') : null,
              ]),
              h('td', {}, h('span.chip', {}, t.source === 'xlsx' ? 'xlsx' : 'page')),
              h('td', {}, ui.taskBadge(t.status)),
              h('td', {}, ui.rigorLabel(t.rigor)),
              h('td', { style: { minWidth: '120px' } }, [
                h('div.progress', {}, h('i', { style: { width: Math.round((t.progress || 0) * 100) + '%' } })),
                h('span.small.faint', {}, Math.round((t.progress || 0) * 100) + '%'),
              ]),
              h('td.num', {}, String(t.total_items || 0)),
              h('td', {}, t.counts
                ? h('span.small', {}, [(t.counts.failed || 0) + ' 失败 · ' + (t.counts.blocked || 0) + ' 阻塞'])
                : h('span.faint', {}, '—')),
              h('td.small', {}, ui.relTime(t.updated_at)),
            ]);
          })),
        ])) : h('div.card', {}, h('div.table-empty', {}, '没有符合条件的任务')),
      ]));
    }).catch(showError);

    function taskMoneyRisk(t) {
      if (!app.balance || !t.counts) return false;
      var remaining = (t.counts.queued || 0) + (t.counts.verifying || 0) + (t.counts.ready || 0);
      // 05 §1.5 的严重级判定需要「任务剩下的条目数 × 当前档位单价」，
      // 余额接口不带 task 上下文，所以这一条只能在前端按任务计算。
      return remaining > 0 && app.balance.balance < remaining * app.balance.thresholds.critical_estimated;
    }
  }

  function taskStateMatches(task, state) {
    if (!task.counts) return false;
    if (state === 'processing') return (task.counts.queued + task.counts.verifying) > 0;
    if (state === 'pending') return (task.counts.blocked + task.counts.failed) > 0;
    if (state === 'done') return task.counts.total > 0 && (task.counts.submitted + task.counts.archived) === task.counts.total;
    return false;
  }

  /**
   * 05 §1.6 的四态映射。服务端已支持 `state=`（Q9 / A3），筛选走服务端，
   * 这样游标分页的每一页都只含匹配行；本地过滤只用于 mock（演示数据一次性返回）。
   * 内部状态本身不下发也不显示，这里先映射再过滤，展示的永远是用户态。
   */
  var USER_STATE_OF = {
    queued: 'processing', verifying: 'processing', retry_wait: 'processing',
    blocked: 'pending', failed: 'pending', editing: 'pending',
    ready: 'done', confirmed: 'done', submitted: 'done',
    archived: 'archived',
  };

  function userStateOf(item) {
    if (item.state) return item.state; // mock 已带用户态
    return USER_STATE_OF[item.status] || 'pending';
  }

  function filterByUserState(items, state) {
    if (!state) return items;
    return items.filter(function (it) { return userStateOf(it) === state; });
  }

  function taskDetailView(outlet, ctx) {
    var taskId = ctx.params[0];
    var stateFilter = (ctx.query && ctx.query.get('state')) || '';
    ui.mount(outlet, page('任务', taskId, h('div.card', {}, '加载中…')));

    Promise.all([
      request('GET', '/tasks/' + encodeURIComponent(taskId)),
      request('GET', '/tasks/' + encodeURIComponent(taskId) + '/stats'),
      // 四态筛选交给服务端（05 §1.6、06 §2.3）：它把用户态翻译成内部状态再查库，
      // 所以游标分页的每一页都是匹配行。mock 一次性返回全量，过滤照旧兜底。
      request('GET', '/tasks/' + encodeURIComponent(taskId) + '/items?limit=200' +
        (stateFilter ? '&state=' + encodeURIComponent(stateFilter) : '')),
    ]).then(function (res) {
      var task = res[0], stats = res[1], pageData = res[2];
      var items = { items: filterByUserState(pageData.items || [], stateFilter) };
      ui.mount(outlet, page('任务 ' + (task.external_task_id || task.task_id), '来源 ' + task.source + ' · 档位 ' + ui.rigorLabel(task.rigor), [
        h('div.grid.cols-4', { style: { marginBottom: '14px' } }, [
          statTile('进度', Math.round((task.progress || 0) * 100) + '%', 'submitted+archived / total'),
          statTile('今日提交', String(stats.submitted_today), 'GET /tasks/{id}/stats'),
          statTile('条目总数', String(task.counts ? task.counts.total : stats.total_items), ''),
          statTile('待处理', String(task.counts ? task.counts.failed + task.counts.blocked : 0), '失败 + 阻塞，不计入进度'),
        ]),
        h('div.row', { style: { marginBottom: '10px' } }, [
          h('span.small.muted', {}, '按用户态筛选：'),
          h('div.segmented', {}, [
            { v: '', l: '全部' }, { v: 'processing', l: '处理中' },
            { v: 'pending', l: '待处理' }, { v: 'done', l: '已完成' },
            { v: 'archived', l: '已归档' },
          ].map(function (opt) {
            return h('button', {
              class: stateFilter === opt.v ? 'on' : '',
              onclick: function () {
                location.hash = '#/tasks/' + task.task_id + (opt.v ? '?state=' + opt.v : '');
              },
            }, opt.l);
          })),
          h('span.spacer'),
          h('button.small', { onclick: function () { exportTask(task); } },
            task.source === 'xlsx' ? '导出 xlsx' : '导出（仅 xlsx 模式）'),
        ]),
        h('div.card.flush', {}, items.items.length ? h('table', {}, [
          h('thead', {}, h('tr', {}, [
            h('th', {}, 'row'), h('th', {}, 'Fact ID'), h('th', {}, '陈述'),
            h('th', {}, '用户态'), h('th', {}, '采纳情况'), h('th', {}, '证据'),
            h('th', {}, '更新'),
          ])),
          h('tbody', {}, items.items.map(function (it) {
            return h('tr', { style: { cursor: 'pointer' }, onclick: function () { location.hash = '#/items/' + it.item_id; } }, [
              h('td.num', {}, String(it.row_seq || '—')),
              h('td.mono', {}, it.fact_id),
              h('td', {}, [
                h('div', { style: { maxWidth: '420px' } }, it.claim_text || h('span.faint', {}, '（详情页可见）')),
              ]),
              h('td', {}, ui.stateBadge(it)),
              h('td', {}, ui.adoptionBadge(it.adoption_status)),
              h('td.num', {}, String((it.evidence_links || []).length)),
              h('td.small', {}, it.version ? 'v' + it.version : '—'),
            ]);
          })),
        ]) : h('div.table-empty', {}, '该筛选下没有条目')),
      ]));
    }).catch(showError);
  }

  function statTile(label, value, hint) {
    return h('div.stat', {}, [
      h('div.label', {}, label),
      h('div.value', {}, value),
      hint ? h('div.hint', {}, hint) : null,
    ]);
  }

  function exportTask(task) {
    if (task.source !== 'xlsx') {
      toast('page 模式没有导出（02 §1.6）', 'error');
      return;
    }
    var exp = window.MSFVExport;
    if (!exp) { toast('导出模块未加载', 'error'); return; }
    var XLSX = window.XLSX;
    exp.exportTask({
      XLSX: XLSX,
      baseUrl: '/api/v1',
      taskId: task.task_id,
      apiKey: 'ak_live_demo',
      fetchImpl: window.fetch,
      save: function (name) {
        // Static demo: no SheetJS in every browser context, so the button
        // reports what would be written instead of silently doing nothing.
        toast('已生成 ' + name + '.xlsx（演示不落盘）', 'ok');
      },
    }).catch(function (e) {
      toast('导出失败：' + (e.code || e.message), 'error');
    });
  }

  // ---- Item detail / edit （02 §1.3、05 §1.6） -----------------------------

  function itemView(outlet, ctx) {
    var itemId = ctx.params[0];
    ui.mount(outlet, page('条目', itemId, h('div.card', {}, '加载中…')));
    request('GET', '/items/' + encodeURIComponent(itemId)).then(function (it) {
      ui.mount(outlet, page('条目 ' + it.fact_id, '任务 ' + it.task_id + ' · 版本 v' + it.version, [
        h('div.card', {}, [
          h('div.row', {}, [ui.stateBadge(it), ui.adoptionBadge(it.adoption_status), h('span.spacer'),
            h('button.small', { onclick: function () { location.hash = '#/tasks/' + it.task_id; } }, '返回任务')]),
          h('p.claim-text', { style: { marginTop: '10px' } }, it.claim_text || '（无陈述原文）'),
          it.rewritten_claim
            ? h('div', {}, [
                h('div.small.muted', {}, '改写后陈述'),
                h('p', {}, it.rewritten_claim),
              ])
            : null,
        ]),

        h('div.card', {}, [
          h('h2', {}, '查证说明'),
          h('p.small.faint', {}, '说明由论证拼装，但不建立「哪条链接支撑哪句话」的逐条对应（B5）。'),
          h('div.explanation', {}, it.explanation || '（暂无）'),
        ]),

        h('div.card', {}, [
          h('h2', {}, '证据'),
          h('p.small.faint', {}, '页面可达性与 raw_key_text 命中在拓展端校验；此处只展示服务端给出的权威性，且它只作辅助判断（B3、B8）。'),
          evidenceBlock(it),
        ]),

        editCard(it),
        dangerCard(it),
      ]));
    }).catch(showError);

    function evidenceBlock(it) {
      var lines = ui.evidenceLines(it.illusion);
      if (!lines.length) return h('p.faint.small', {}, '没有证据项。');
      var groups = [];
      it.illusion.content.forEach(function (section) {
        groups.push(h('div', {}, [
          h('div.fact-point', {}, '子事实点：' + section.fact_point),
          h('div.note-block', {}, [
            section.verification_note.head ? h('div.note-head', {}, section.verification_note.head) : null,
            (section.verification_note.content || []).map(function (ev) {
              return ui.evidenceRow(ev, null, {
                feedback: false,
                onOpen: function () { toast('演示：真实环境会打开 ' + ev.link); },
              });
            }),
            section.verification_note.tail ? h('div.note-tail', {}, section.verification_note.tail) : null,
          ]),
        ]));
      });
      return h('div', {}, groups);
    }

    function editCard(it) {
      var adoption = h('select', {}, S.ADOPTION.map(function (a) {
        return h('option', { value: a.value, selected: a.value === it.adoption_status }, a.label);
      }));
      adoption.value = it.adoption_status || '';
      var rewritten = h('textarea', { value: it.rewritten_claim || '' });
      var explanation = h('textarea', { value: it.explanation || '', style: { minHeight: '120px' } });
      var links = h('textarea', {
        value: (it.evidence_links || []).map(function (l) { return l.url; }).join('\n'),
        placeholder: '每行一条',
      });

      var save = function () {
        var body = {
          adoption_status: adoption.value || null,
          rewritten_claim: rewritten.value,
          explanation: explanation.value,
          evidence_links: links.value.split('\n').map(function (s) { return s.trim(); }).filter(Boolean),
        };
        if (!body.adoption_status) delete body.adoption_status;
        var confirm = body.adoption_status === 'rewrite' && String(body.rewritten_claim).trim() === ''
          ? Promise.resolve(false)
          : Promise.resolve(true);
        confirm.then(function (ok) {
          if (!ok) { toast('改写结论必须填写改写后的陈述', 'error'); return; }
          request('PATCH', '/items/' + encodeURIComponent(it.item_id), body)
            .then(function () {
              toast('已保存，所有读取路径立即生效', 'ok');
              render();
            })
            .catch(showError);
        });
      };

      return h('div.card', {}, [
        h('h2', {}, '人工编辑'),
        h('p.small.faint', {}, '保存会写入人工版本并记审计；说明文本会经过一次免费润色（Q2）。'),
        h('label.field', {}, [h('span', {}, '采纳情况'), adoption]),
        h('label.field', {}, [h('span', {}, '改写后陈述（仅「改写」时必填）'), rewritten]),
        h('label.field', {}, [h('span', {}, '查证说明'), explanation]),
        h('label.field', {}, [h('span', {}, '证据链接（每行一条）'), links]),
        h('div.row', {}, [h('button.primary', { onclick: save }, '保存修改')]),
      ]);
    }

    function dangerCard(it) {
      return h('div.card', {}, [
        h('h2', {}, '其它操作'),
        h('div.row', {}, [
          h('button', {
            onclick: function () {
              request('POST', '/items/' + encodeURIComponent(it.item_id) + '/retry')
                .then(function () { toast('已重新入队（不重复计费）', 'ok'); render(); })
                .catch(showError);
            },
          }, '重试'),
          h('button', {
            onclick: function () {
              ui.confirmDialog({
                title: '重新核查',
                message: '会生成新的当前版本并重新计费，原条目转为历史版本保留，便于对比。继续？',
                okLabel: '重新核查',
                danger: false,
              }).then(function (ok) {
                if (!ok) return;
                request('POST', '/items/' + encodeURIComponent(it.item_id) + '/recheck')
                  .then(function (res) {
                    toast('已创建 ' + res.item_id, 'ok');
                    location.hash = '#/items/' + res.item_id;
                    render();
                  })
                  .catch(showError);
              });
            },
          }, '重新核查'),
          h('button.danger', {
            onclick: function () {
              ui.confirmDialog({
                title: '删除条目',
                message: '删除后条目不再出现在任务里；若存在历史版本，会自动恢复上一版。',
                okLabel: '删除',
              }).then(function (ok) {
                if (!ok) return;
                request('DELETE', '/items/' + encodeURIComponent(it.item_id))
                  .then(function () { toast('已删除', 'ok'); location.hash = '#/tasks/' + it.task_id; render(); })
                  .catch(showError);
              });
            },
          }, '删除'),
        ]),
      ]);
    }
  }

  // ---- Upload (03 §5.1–5.4) ----------------------------------------------

  var COLUMN_KEYS = [
    { key: 'factId', label: 'Fact ID', hint: '事实点主键' },
    { key: 'claim', label: '待改写事实点', hint: '待查证陈述' },
    { key: 'adoptionStatus', label: '采纳情况', hint: '结果回写' },
    { key: 'explanation', label: '查证说明', hint: '结果回写' },
    { key: 'rewrittenClaim', label: '改写后事实点', hint: '结果回写' },
    { key: 'evidenceLinks', label: '证据链接', hint: '结果回写' },
    { key: 'workflow', label: '作业流程', hint: '状态转换' },
  ];

  function normalizeHeader(s) {
    var out = String(s || '').replace(/\s+/g, '').replace(/（/g, '(').replace(/）/g, ')');
    var tail = /\(([^()]*)\)$/.exec(out);
    return (tail ? tail[1] : out).toLowerCase();
  }

  /**
   * 补齐 `column_mapping` 的七个键（06 §2.3）。未映射的列写空串——服务端只校验
   * 键是否存在，值留空表示该列不参与导入；缺键则整个请求 400。
   * 空陈述的行由服务端标 `no_need`，所以 claim 必须映射。
   */
  function completeMapping(mapping) {
    var out = {};
    COLUMN_KEYS.forEach(function (col) {
      out[col.key] = mapping[col.key] || '';
    });
    return out;
  }

  function uploadView(outlet) {
    var parsed = { headers: [], rows: [], fileName: '', sheetName: '' };
    var mapping = {};
    var fileInput = h('input', { type: 'file', accept: '.xlsx,.xls,.csv' });
    var previewSlot = h('div', {}, h('p.faint.small', {}, '选择文件后在这里预览。没有真实文件时可用「载入示例表」。'));

    function applyParsed(headers, rows, source) {
      parsed.headers = headers;
      parsed.rows = rows;
      mapping = {};
      COLUMN_KEYS.forEach(function (col) {
        var hit = headers.filter(function (hd) {
          return normalizeHeader(hd).indexOf(normalizeHeader(col.label)) >= 0 ||
            normalizeHeader(hd) === normalizeHeader(col.key);
        })[0];
        if (hit) mapping[col.key] = hit;
      });
      shapePreview(source);
    }

    function shapePreview(source) {
      var mapped = COLUMN_KEYS.map(function (col) {
        return h('label.field', {}, [
          h('span', {}, col.label + ' — ' + col.hint),
          h('select', {
            onchange: function (e) { mapping[col.key] = e.target.value; },
          }, [h('option', { value: '' }, '（未映射）')].concat(parsed.headers.map(function (hd) {
            return h('option', { value: hd, selected: mapping[col.key] === hd }, hd);
          }))),
        ]);
      });

      var previewRows = parsed.rows.slice(0, 5);
      ui.mount(previewSlot, [
        h('div.banner.info', {}, '来源：' + source + ' · 表头 ' + parsed.headers.length + ' 列 · 数据 ' + parsed.rows.length + ' 行'),
        h('div.grid.cols-2', {}, mapped),
        h('h3', { style: { margin: '12px 0 6px' } }, '本地预览（前 5 行）'),
        h('div', { style: { overflowX: 'auto' } }, h('table', {}, [
          h('thead', {}, h('tr', {}, parsed.headers.map(function (hd) { return h('th', {}, hd); }))),
          h('tbody', {}, previewRows.map(function (row) {
            return h('tr', {}, parsed.headers.map(function (hd) {
              return h('td.small', {}, String(row[hd] === undefined ? '' : row[hd]));
            }));
          })),
        ])),
        h('div.row', { style: { marginTop: '12px' } }, [
          h('button.primary', { onclick: submit }, '确认导入并提交核查'),
          h('span.small.faint', {}, '只上传映射列与 row_seq；行数上限 5000（03 §5.2）'),
        ]),
      ]);
    }

    function submit() {
      var claimHeader = mapping.claim;
      var factHeader = mapping.factId;
      if (!claimHeader || !factHeader) { toast('至少需要映射 Fact ID 与待改写事实点', 'error'); return; }
      var rows = parsed.rows.map(function (row, i) {
        return {
          row_seq: i + 1,
          fact_id: String(row[factHeader] || ''),
          claim: String(row[claimHeader] || ''),
          workflow_raw: mapping.workflow ? String(row[mapping.workflow] || '') : '',
        };
      });
      var ids = {};
      var bad = [];
      rows.forEach(function (r) {
        if (!r.fact_id) bad.push({ row_seq: r.row_seq, reason: 'E_VALIDATION', field: 'fact_id' });
        if (ids[r.fact_id]) bad.push({ row_seq: r.row_seq, reason: 'E_VALIDATION', field: 'fact_id', detail: '重复' });
        ids[r.fact_id] = true;
      });
      request('POST', '/upload/xlsx', {
        query_id: 'Q-' + new Date().toISOString().slice(0, 10),
        // 文件名 / 表名 / 表头落到 xlsx_uploads（02 §4、06 §2.3）：事后要能回答
        // 「这批是哪个文件、按哪七列映射上传的」，服务端不保存文件正文（B4）。
        file_name: parsed.fileName || '',
        sheet_name: parsed.sheetName || '',
        headers_json: JSON.stringify(parsed.headers || []),
        // 06 §2.3：服务端要求七个键齐全（值可为空串，表示该列未映射），
        // 只传命中的列会被整个请求拒掉。回写列先原样保留映射，未映射记空。
        column_mapping: completeMapping(mapping),
        rows: rows,
        rigor: 'full',
      }).then(function (res) {
        var extra = bad.length ? '（本地预检发现 ' + bad.length + ' 行问题）' : '';
        toast('已接受 ' + res.accepted_rows + ' 行，跳过 ' + res.skipped_rows + ' 行 ' + extra, 'ok');
        location.hash = '#/tasks';
        render();
      }).catch(showError);
    }

    fileInput.addEventListener('change', function () {
      var file = fileInput.files && fileInput.files[0];
      if (!file) return;
      if (!window.XLSX) {
        toast('未加载 SheetJS，改用示例表', 'error');
        loadSample();
        return;
      }
      var reader = new FileReader();
      reader.onload = function (e) {
        try {
          var wb = window.XLSX.read(e.target.result, { type: 'array' });
          var sheet = wb.Sheets[wb.SheetNames[0]];
          var json = window.XLSX.utils.sheet_to_json(sheet, { defval: '' });
          var headers = json.length ? Object.keys(json[0]) : [];
          parsed.sheetName = wb.SheetNames[0] || '';
          applyParsed(headers, json, file.name);
          parsed.fileName = file.name;
        } catch (err) {
          toast('解析失败：' + err.message, 'error');
        }
      };
      reader.readAsArrayBuffer(file);
    });

    function loadSample() {
      var headers = COLUMN_KEYS.map(function (c) { return c.label; });
      var rows = [
        { 'Fact ID': 'N0001', '待改写事实点': '公司成立于 1999 年', '作业流程': 'pending' },
        { 'Fact ID': 'N0002', '待改写事实点': '总部位于深圳', '作业流程': 'pending' },
        { 'Fact ID': 'N0003', '待改写事实点': '', '作业流程': 'pending' },
      ];
      applyParsed(headers, rows, '示例表（3 行，含 1 行空陈述）');
    }

    ui.mount(outlet, page('上传 xlsx', '本地筛选、列映射、预览后再上传；导出也在客户端生成（B4）', [
      h('div.card', {}, [
        h('h2', {}, '1. 选择文件'),
        h('div.row', {}, [fileInput, h('button.small', { onclick: loadSample }, '载入示例表')]),
        h('p.small.faint', { style: { marginTop: '8px' } },
          '只会把映射后的列与原始行号上传；整张表不会离开浏览器。'),
      ]),
      h('div.card', {}, [h('h2', {}, '2. 列映射与预览'), previewSlot]),
      h('div.card', {}, [
        h('h2', {}, '导出规则（03 §5.5）'),
        h('ul.small.muted', {}, [
          h('li', {}, '导出前客户端校验 row_seq 连续、行数一致；不满足则拒绝生成。'),
          h('li', {}, '「证据链接」列在单元格内用换行分隔，只写 URL 本身。'),
          h('li', {}, 'workflow = ignore 的行保留占位，不删除。'),
        ]),
      ]),
    ]));
  }

  // ---- Settings (05 §1.2 升级、§1.5 预警) ---------------------------------

  function settingsView(outlet) {
    var me = app.me || session.get('me', {});
    // 偏好随 GET /me 返回（06 §2.5）；没有独立的 GET /me/preferences。
    var prefs = me.preferences || {};
    var code = h('input', { type: 'text', placeholder: 'INV-DEMO' });
    var warnOverride = h('input', {
      type: 'number', placeholder: '留空跟随系统',
      value: prefs.low_credit_warn === undefined || prefs.low_credit_warn === null ? '' : String(prefs.low_credit_warn),
    });
    var warnEnabled = h('input', { type: 'checkbox', checked: prefs.low_credit_notify !== false });
    var defaultRigor = h('select', {}, (me.rigors || ['full', 'norm']).map(function (r) {
      return h('option', { value: r, selected: r === (prefs.default_rigor || 'full') }, ui.rigorLabel(r));
    }));
    defaultRigor.value = prefs.default_rigor || 'full';

    ui.mount(outlet, page('账号设置', '邀请码升级与低额度预警', [
      h('div.card', {}, [
        h('h2', {}, '账号'),
        h('div.grid.cols-2', {}, [
          h('div', {}, [h('div.small.muted', {}, 'User ID'), h('div.mono', {}, me.user_id || '—')]),
          h('div', {}, [h('div.small.muted', {}, '等级'), h('div', {},
            me.authority === 'cobuilder' ? '共建者（可用简洁档）' : '基础账号（不可用简洁档）')]),
          h('div', {}, [h('div.small.muted', {}, '注册方式'), h('div', {}, me.registered_via === 'invite' ? '邀请码' : '公开注册')]),
          h('div', {}, [h('div.small.muted', {}, '可用档位'), h('div', {}, (me.rigors || []).map(ui.rigorLabel).join(' / ') || '—')]),
        ]),
      ]),
      h('div.card', {}, [
        h('h2', {}, '邀请码升级'),
        h('p.small.muted', {}, '基础账号填入有效邀请码后升级为共建者，已有的 key 不需要重建（05 §1.2）。'),
        h('div.row', {}, [code, h('button.primary', {
          onclick: function () {
            request('POST', '/me/invite-upgrade', { invite_code: code.value.trim() })
              .then(function (res) {
                toast('已升级，可用档位：' + res.rigors.map(ui.rigorLabel).join(' / '), 'ok');
                return refreshMe();
              })
              .then(render)
              .catch(showError);
          },
        }, '升级')]),
      ]),
      h('div.card', {}, [
        h('h2', {}, '低额度预警'),
        h('p.small.faint', {}, '保存调用 PATCH /me/preferences，只提交被改动的项；返回的是合并默认值后的生效值（D-1）。'),
        h('label.check', { style: { marginBottom: '10px' } }, [warnEnabled, '启用提醒']),
        h('label.field', {}, [h('span', {}, '按积分绝对值覆写提醒阈值'), warnOverride]),
        h('label.field', {}, [h('span', {}, '新任务默认档位'), defaultRigor]),
        h('button', {
          onclick: function () {
            // 字段名以服务端 DTO 为准：low_credit_notify / low_credit_warn /
            // default_rigor。未知字段会被 400 拒掉（decodeJSON 不允许未知键）。
            var body = {
              low_credit_notify: warnEnabled.checked,
              default_rigor: defaultRigor.value,
            };
            if (warnOverride.value !== '') body.low_credit_warn = Number(warnOverride.value);
            request('PATCH', '/me/preferences', body)
              .then(function (p) {
                toast('已保存：提醒阈值 ' + p.low_credit_warn + '，默认档位 ' +
                  ui.rigorLabel(p.default_rigor), 'ok');
                return refreshMe();
              })
              .then(function () { render(); })
              .catch(showError);
          },
        }, '保存'),
      ]),
    ]));
  }

  // ---- Manual (05 §1.7) ---------------------------------------------------

  function manualView(outlet) {
    var items = [
      ['`task_id` / `fact_id` 的用途',
        '它们是您自己的任务与事实点标识，用于对账、每日提交统计（page 模式按 task_id + 日期）与证据组命名。它们不含任何内部信息。'],
      ['权威性只是辅助判断',
        '「来源是否权威」由平台结合模型判断与来源白名单给出，仅用于帮您快速定位可能更可靠的来源，不能作为判断结论正确与否的唯一依据。请以来源原文为准。'],
      ['查证说明的范围',
        '查证说明概括了核查结论与依据，但不逐条标注「哪条链接支撑哪句话」。如需逐条核对，请打开证据链接查看原文。'],
      ['不提供「仅权威来源」过滤',
        '平台不提供「只用权威来源」选项，因为大量可查证事实并不存在官方来源；缺少权威来源时会如实标注。'],
      ['积分与重试',
        '按档位计价（严谨 5 / 标准 4 / 简洁 2）。核查失败不计费；重试不计费，但有条目级与每日用户级两层上限。'],
      ['数据与隐私',
        '仅用于完成核查与对账；您可以导出自己的结果、删除条目（删除后从任务中移除，存在历史版本时会自动恢复上一版），或停用全部 Key 来终止访问。'],
    ];
    ui.mount(outlet, page('用户手册', '以下六条是产品对用户的承诺（05 §1.7）', h('div.card', {}, items.map(function (pair) {
      return h('div', { style: { marginBottom: '14px' } }, [
        h('h3', { style: { marginBottom: '4px' } }, pair[0]),
        h('p.muted', {}, pair[1]),
      ]);
    }))));
  }

  // ---- Debug: what the demo derives from contracts ------------------------

  function debugView(outlet) {
    var ids = Object.keys(S.CONTRACTS);
    var rows = ids.map(function (id) {
      var c = S.CONTRACTS[id];
      return h('tr', {}, [
        h('td.mono.small', {}, id),
        h('td.small', {}, c.doc || '—'),
        h('td.small.muted', {}, c.notes || ''),
      ]);
    });
    ui.mount(outlet, page('契约覆盖', '静态页的枚举、阈值与文案都来自这批样本', [
      h('div.card', {}, [
        h('p.small.muted', {}, '生成方式：node tools/build-web-assets.js。样本目录 server/testdata/contracts 是唯一来源，禁止手改生成物。'),
        h('p.small.muted', {}, '共 ' + ids.length + ' 个样本。'),
      ]),
      h('div.card.flush', {}, h('table', {}, [
        h('thead', {}, h('tr', {}, [h('th', {}, 'id'), h('th', {}, 'doc'), h('th', {}, '用途')])),
        h('tbody', {}, rows),
      ])),
    ]));
  }

  // ---- Shared error handling ---------------------------------------------

  function showError(err) {
    if (!err) return;
    if (err.code === 'E_UNAUTHORIZED' || err.status === 401) {
      client.clearSession();
      location.hash = '#/login';
      render();
      return;
    }
    if (err.code === 'E_NETWORK') {
      toast('连不上后端（' + client.config().baseUrl + '）。切回演示模式可用 ?api=demo。', 'error');
      return;
    }
    toast((err.code ? err.code + ' · ' : '') + err.message, 'error');
  }

  // ---- Router -------------------------------------------------------------

  var router;

  function render() {
    var authed = !!token();
    var hash = location.hash || '#/tasks';

    if (!authed) {
      var guest = document.createElement('div');
      ui.mount(root, guest);
      if (hash.indexOf('#/register') === 0) registerView(guest);
      else if (hash !== '#/login') { location.hash = '#/login'; return; }
      else loginView(guest);
      return;
    }

    refreshBalance();
    if (!app.me) refreshMe();

    // Build the shell once per render, then let the view paint into its outlet.
    var outlet = h('div');
    ui.mount(root, shell(hash, outlet));
    dispatch(outlet);
  }

  function dispatch(outlet) {
    var hash = location.hash || '#/tasks';
    var path = hash.split('?')[0];
    var query = new URLSearchParams(hash.split('?')[1] || '');
    var m;

    if (path === '#/tasks') return tasksView(outlet, { query: query });
    if ((m = /^#\/tasks\/(.+)$/.exec(path))) return taskDetailView(outlet, { params: [m[1]], query: query });
    if ((m = /^#\/items\/(.+)$/.exec(path))) return itemView(outlet, { params: [m[1]], query: query });
    if (path === '#/keys') return keysView(outlet);
    if (path === '#/credits') return creditsView(outlet);
    if (path === '#/upload') return uploadView(outlet);
    if (path === '#/settings') return settingsView(outlet);
    if (path === '#/manual') return manualView(outlet);
    if (path === '#/debug') return debugView(outlet);
    if (path === '#/register') { location.hash = '#/tasks'; return; }
    location.hash = '#/tasks';
  }

  window.addEventListener('hashchange', function () { render(); });
  window.addEventListener('DOMContentLoaded', function () {
    if (!token() && (location.hash === '' || location.hash === '#/')) location.hash = '#/login';
    refreshMe().then(render, render);
  });

  // Expose for the test harness.
  window.MSFVUserApp = { render: render, request: request, mock: mock, client: client };
})();
