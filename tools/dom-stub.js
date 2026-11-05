'use strict';

/**
 * Minimal DOM shim for the static front-end tests.
 *
 * Node has no DOM, and the Alpha pages are deliberately dependency-free, so
 * there is no jsdom in the tree. This implements only what `web/shared/ui/ui.js`
 * and the page code touch: element creation, classList, style, dataset,
 * attributes, children, text content, events, and enough `querySelector` for
 * the assertions the tests make.
 *
 * It is NOT a browser. Anything that depends on layout, paint, or real event
 * propagation must be verified by opening the pages, not by these tests.
 */

class ClassList {
  constructor(el) { this.el = el; }
  _list() { return this.el._classes; }
  add(...names) { for (const n of names) if (n) this._list().add(n); }
  remove(...names) { for (const n of names) this._list().delete(n); }
  contains(n) { return this._list().has(n); }
  toggle(n, force) {
    const has = this.contains(n);
    const want = force === undefined ? !has : !!force;
    if (want) this.add(n); else this.remove(n);
    return want;
  }
  get value() { return Array.from(this._list()).join(' '); }
}

class Node {
  constructor() {
    this.parentNode = null;
    this.childNodes = [];
  }
}

class TextNode extends Node {
  constructor(text) {
    super();
    this.nodeType = 3;
    this._text = String(text);
  }
  get textContent() { return this._text; }
  set textContent(v) { this._text = String(v); }
}

class Element extends Node {
  constructor(tagName) {
    super();
    this.nodeType = 1;
    this.tagName = String(tagName || 'div').toUpperCase();
    this.localName = String(tagName || 'div').toLowerCase();
    this.attributes = {};
    this._classes = new Set();
    this.classList = new ClassList(this);
    this.style = {};
    this.dataset = {};
    this._listeners = new Map();
    this._value = '';
    this.checked = false;
    this.disabled = false;
    this.files = [];
    this._id = '';
  }

  /**
   * Browsers reflect `input.value` from the attribute until a script assigns to
   * it. The adapter relies on that for radio values, so mirror it.
   */
  get value() {
    if (this._value !== '') return this._value;
    const attr = this.getAttribute('value');
    return attr === null ? '' : attr;
  }
  set value(v) { this._value = String(v); }

  get id() { return this._id; }
  set id(v) { this._id = String(v); }

  get className() { return this.classList.value; }
  set className(v) {
    this._classes = new Set(String(v).split(/\s+/).filter(Boolean));
  }

  get children() {
    return this.childNodes.filter((c) => c.nodeType === 1);
  }

  get firstChild() { return this.childNodes[0] || null; }

  /** Browser parity: the parent when it is an element, else null. */
  get parentElement() {
    return this.parentNode && this.parentNode.nodeType === 1 ? this.parentNode : null;
  }

  appendChild(child) {
    if (!child) return child;
    if (child.parentNode) child.parentNode.removeChild(child);
    child.parentNode = this;
    this.childNodes.push(child);
    return child;
  }

  removeChild(child) {
    const i = this.childNodes.indexOf(child);
    if (i >= 0) this.childNodes.splice(i, 1);
    child.parentNode = null;
    return child;
  }

  remove() {
    if (this.parentNode) this.parentNode.removeChild(this);
  }

  setAttribute(name, value) {
    this.attributes[name] = String(value);
    if (name === 'class') this.className = value;
    if (name === 'id') this.id = value;
  }

  getAttribute(name) { return Object.prototype.hasOwnProperty.call(this.attributes, name) ? this.attributes[name] : null; }

  addEventListener(type, fn) {
    if (!this._listeners.has(type)) this._listeners.set(type, []);
    this._listeners.get(type).push(fn);
  }

  removeEventListener(type, fn) {
    const list = this._listeners.get(type) || [];
    const i = list.indexOf(fn);
    if (i >= 0) list.splice(i, 1);
  }

  dispatchEvent(event) {
    // Node ships a global `Event` whose `target` is getter-only; browsers allow
    // assignment. Only set it when the property is writable.
    try { event.target = event.target || this; } catch (e) { /* read-only target */ }
    const list = this._listeners.get(event.type) || [];
    for (const fn of list.slice()) fn.call(this, event);
    return true;
  }

  focus() { this._focused = true; }
  blur() { this._focused = false; }

  click() {
    // Browser default action for a radio: it becomes checked and its siblings
    // in the same named group are unchecked. The adapter depends on this.
    if (this.localName === 'input' && this.getAttribute('type') === 'radio') {
      const name = this.getAttribute('name');
      if (name && this.parentNode) {
        const group = [];
        walk(this.parentNode, (el) => {
          if (el.localName === 'input' && el.getAttribute('type') === 'radio' && el.getAttribute('name') === name) group.push(el);
        });
        for (const el of group) el.checked = false;
      }
      this.checked = true;
    }
    return this.dispatchEvent({ type: 'click', preventDefault() {} });
  }

  get textContent() {
    let out = '';
    for (const c of this.childNodes) out += c.textContent;
    return out;
  }

  set textContent(v) {
    this.childNodes = [];
    if (v !== '' && v !== null && v !== undefined) this.appendChild(new TextNode(v));
  }

  /** jsdom-parity shim: code reading `innerText` gets the same text. */
  get innerText() { return this.textContent; }
  set innerText(v) { this.textContent = v; }

  get innerHTML() { return this._innerHTML || ''; }
  set innerHTML(v) { this._innerHTML = String(v); this.childNodes = []; }

  // Selector support is deliberately tiny: tag, .class, #id, and descendant
  // combinations of those, which is all the tests ask for.
  matches(selector) {
    return selector.split(/\s+/).every((part) => matchSimple(this, part));
  }

  querySelector(selector) {
    const parts = String(selector).trim().split(/\s+/);
    const last = parts.pop();
    const candidates = [];
    walk(this, (el) => candidates.push(el));
    for (const el of candidates) {
      if (!matchSimple(el, last)) continue;
      if (!parts.length) return el;
      let node = el.parentNode;
      let need = parts.length - 1;
      while (node && need >= 0) {
        if (node.nodeType === 1 && matchSimple(node, parts[need])) need -= 1;
        node = node.parentNode;
      }
      if (need < 0) return el;
    }
    return null;
  }

  querySelectorAll(selector) {
    const parts = String(selector).trim().split(/\s+/);
    const last = parts.pop();
    const out = [];
    walk(this, (el) => {
      if (!matchSimple(el, last)) return;
      if (!parts.length) { out.push(el); return; }
      let node = el.parentNode;
      let need = parts.length - 1;
      while (node && need >= 0) {
        if (node.nodeType === 1 && matchSimple(node, parts[need])) need -= 1;
        node = node.parentNode;
      }
      if (need < 0) out.push(el);
    });
    return out;
  }

  showModal() { this._open = true; }
  close() {
    this._open = false;
    this.dispatchEvent({ type: 'close' });
  }
}

function walk(root, fn) {
  for (const child of root.childNodes) {
    if (child.nodeType !== 1) continue;
    fn(child);
    walk(child, fn);
  }
}

/**
 * Match one compound simple selector: `tag`, `.a.b`, `#id`, `[attr=value]`,
 * or any combination (`input[type=radio]`). Descendant combinators are handled
 * by the caller. Anything more exotic (pseudo-classes, siblings) is unsupported
 * and will simply not match — the tests do not need it.
 */
function matchSimple(el, part) {
  if (!part) return true;

  // `:checked` is the only pseudo-class the adapter's tests rely on.
  const wantsChecked = /:checked/.test(part);
  if (wantsChecked && !el.checked) return false;
  let rest = part.replace(/:checked/g, '').replace(/:[\w-]+(\([^)]*\))?/g, '');

  const attrRe = /\[([\w-]+)(?:([~^$*]?=)["']?([^\]"']*)["']?)?\]/g;
  let m;
  while ((m = attrRe.exec(rest))) {
    const [, name, op, want] = m;
    const actual = el.getAttribute(name);
    if (actual === null) return false;
    if (op === '=' && actual !== want) return false;
    if (op === '^=' && !actual.startsWith(want)) return false;
    if (op === '$=' && !actual.endsWith(want)) return false;
    if (op === '*=' && !actual.includes(want)) return false;
    if (op === '~=' && !actual.split(/\s+/).includes(want)) return false;
  }
  rest = rest.replace(attrRe, '');

  const idMatch = /#([\w-]+)/.exec(rest);
  if (idMatch && el.id !== idMatch[1]) return false;
  rest = rest.replace(/#[\w-]+/g, '');

  const classes = (rest.match(/\.[\w-]+/g) || []).map((c) => c.slice(1));
  for (const c of classes) if (!el.classList.contains(c)) return false;
  rest = rest.replace(/\.[\w-]+/g, '');

  const tag = rest.trim();
  return !tag || el.localName === tag.toLowerCase();
}

function install() {
  const byId = new Map();
  const document = {
    createElement(tag) {
      const el = new Element(tag);
      return el;
    },
    createTextNode(text) { return new TextNode(text); },
    body: new Element('body'),
    documentElement: new Element('html'),
    querySelector(sel) { return this.body.querySelector(sel); },
    querySelectorAll(sel) { return this.body.querySelectorAll(sel); },
    getElementById(id) {
      // Walk the tree: elements get their id assigned after creation, so an
      // insertion-time registry would miss them.
      let found = null;
      walk(this.body, (el) => { if (!found && el.id === id) found = el; });
      if (!found && this.body.id === id) found = this.body;
      return found;
    },
    /** Test-harness helper: attach a fixture element with an id. */
    _attach(id, tag) {
      const el = new Element(tag || 'div');
      el.id = id;
      byId.set(id, el);
      this.body.appendChild(el);
      return el;
    },
  };
  const storage = new Map();
  const localStorage = {
    getItem: (k) => (storage.has(k) ? storage.get(k) : null),
    setItem: (k, v) => storage.set(k, String(v)),
    removeItem: (k) => storage.delete(k),
    key: (i) => Array.from(storage.keys())[i],
    get length() { return storage.size; },
    clear: () => storage.clear(),
  };

  global.document = document;
  global.Node = Node;
  global.Element = Element;
  global.HTMLElement = Element;
  // The adapter takes the native value setter from these prototypes (03 §2.2).
  global.HTMLInputElement = Element;
  global.HTMLTextAreaElement = Element;
  global.localStorage = localStorage;
  global.location = { hash: '' };
  global.self = global;
  return { document, localStorage };
}

module.exports = { install, Element, TextNode, Node };
