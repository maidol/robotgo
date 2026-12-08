// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.
//
// ego-structure-probe.mjs prints an ego_script source that maps the structure
// of an open 163 compose window, for aligning the netease overlay and
// fixtures/netease.html. Run it only on a Space the user has handed back:
//
//   node docs/ego-webmail/test/ego-structure-probe.mjs <spaceId>
//
// The script takes the Space over, reads the page, hands it back and prints one
// line `M3X8_STRUCT {json}`. It reports tags, class names (each cut to 40
// characters), roles, input types, visibility, counts and whether the send
// buttons and the upload control sit in the top or bottom half of the window.
// It never reports textContent, value, title, href or an aria-label's value:
// words are only compared inside the page, and a whitelist checks every field
// before anything is printed.

const spaceId = Number(process.argv[2]);
if (!Number.isInteger(spaceId) || spaceId <= 0) {
  console.error('usage: node ego-structure-probe.mjs <spaceId>');
  process.exit(1);
}

// pageProbe runs in the page. Its result holds only structure.
function pageProbe() {
  const norm = s => s.replace(/\s+/g, '');
  const own = el => norm([...el.childNodes].filter(n => n.nodeType === 3).map(n => n.nodeValue).join(''));
  const visible = el => {
    const r = el.getBoundingClientRect();
    const cs = getComputedStyle(el);
    return r.width > 0 && r.height > 0 && cs.visibility !== 'hidden' && cs.display !== 'none';
  };
  const cls = el => [...el.classList].map(c => c.slice(0, 40));
  const sig = el => ({
    tag: el.tagName.toLowerCase(), cls: cls(el), role: el.getAttribute('role') || '',
    type: el.getAttribute('type') || '', aria: el.hasAttribute('aria-label'), visible: visible(el),
  });
  const chain = (el, stop, n = 4) => {
    const out = [];
    for (let p = el.parentElement; p && out.length < n && p !== stop?.parentElement; p = p.parentElement) out.push(sig(p));
    return out;
  };
  const all = [...document.querySelectorAll('*')];
  const sends = all.filter(el => own(el) === '发送' && visible(el));
  const entry = all.filter(el => own(el) === '写信' && visible(el));
  const loggedOut = ['iframe[id^="x-URS-iframe"]', 'iframe[src*="dl.reg.163.com"]']
    .map(s => [...document.querySelectorAll(s)].filter(visible).length);

  // The compose window is the smallest element holding every visible send
  // button and an iframe.
  let root = null;
  if (sends.length) {
    root = sends[0];
    while (root && !(sends.every(s => root.contains(s)) && root.querySelector('iframe'))) root = root.parentElement;
  }
  const res = { entry: entry.map(el => ({ ...sig(el), chain: chain(el, null, 2) })), loggedOut, composer: null };
  if (!root) return res;

  const rr = root.getBoundingClientRect();
  const half = el => {
    const r = el.getBoundingClientRect();
    return r.top + r.height / 2 < rr.top + rr.height / 2 ? 'top' : 'bottom';
  };
  const inRoot = [...root.querySelectorAll('*')];
  const labelled = word => inRoot.filter(el => own(el) === word && visible(el)).map(el => {
    // The field a label belongs to is the nearest ancestor that holds an input.
    let box = el.parentElement;
    while (box && box !== root && !box.querySelector('input,textarea,[contenteditable="true"]')) box = box.parentElement;
    const field = box && box !== root ? box.querySelector('input,textarea,[contenteditable="true"]') : null;
    return {
      label: sig(el), box: box && box !== root ? sig(box) : null,
      field: field ? { ...sig(field), chain: chain(field, box, 3) } : null,
    };
  });
  const groups = new Map();
  for (const el of inRoot) {
    if (!el.matches('input,textarea,iframe,button,[role],[contenteditable],ul,li')) continue;
    const s = sig(el);
    const k = JSON.stringify(s);
    groups.set(k, (groups.get(k) || 0) + 1);
  }
  const iframes = [...root.querySelectorAll('iframe')].map(f => {
    let doc = null;
    try { doc = f.contentDocument; } catch { /* cross-origin */ }
    return {
      ...sig(f), chain: chain(f, root, 3), sameOrigin: !!doc,
      designMode: doc ? doc.designMode === 'on' : null,
      bodyEditable: doc?.body ? doc.body.isContentEditable : null,
      bodyCls: doc?.body ? cls(doc.body) : [],
    };
  });
  const files = [...root.querySelectorAll('input[type=file]')];
  const fileOutside = [...document.querySelectorAll('input[type=file]')].filter(f => !root.contains(f)).length;
  const blocks = inRoot.filter(el => [...el.classList].some(c => /emailblock|addr|chip/i.test(c)));
  const blockCls = new Map();
  for (const el of blocks) for (const c of cls(el)) if (/emailblock|addr|chip/i.test(c)) blockCls.set(c, (blockCls.get(c) || 0) + 1);
  res.composer = {
    root: { ...sig(root), chain: chain(root, null, 3) },
    sends: sends.map(el => ({ ...sig(el), half: half(el), chain: chain(el, root, 3) })),
    subject: labelled('主题'),
    to: labelled('收件人'),
    iframes,
    files: files.map(f => ({ ...sig(f), multiple: f.multiple, half: half(f.parentElement || f), chain: chain(f, root, 3) })),
    fileOutside,
    blockClasses: [...blockCls].map(([c, n]) => ({ cls: c, n })),
    groups: [...groups].slice(0, 150).map(([k, n]) => ({ ...JSON.parse(k), n })),
  };
  return res;
}

const source = `
const KEYS = new Set(['entry','loggedOut','composer','root','sends','subject','to','iframes','files','fileOutside',
  'blockClasses','groups','tag','cls','role','type','aria','visible','chain','half','label','box','field','sameOrigin',
  'designMode','bodyEditable','bodyCls','multiple','n','pages','page163','error']);
const SAFE = /^[A-Za-z0-9_:.\\-]{0,40}$/;
function check(v, path) {
  if (v === null || typeof v === 'boolean' || typeof v === 'number') return;
  if (typeof v === 'string') { if (!SAFE.test(v)) throw new Error('unsafe string at ' + path); return; }
  if (Array.isArray(v)) { v.forEach((x, i) => check(x, path + '[' + i + ']')); return; }
  for (const [k, x] of Object.entries(v)) {
    if (!KEYS.has(k)) throw new Error('key not allowed: ' + path + '.' + k);
    check(x, path + '.' + k);
  }
}
const task = await takeOverTaskSpace(${spaceId});
let out;
try {
  const tabs = await task.tabs();
  const hosts = [];
  for (const t of tabs) {
    let h = '';
    const p = t.page || t;
    try { h = new URL(typeof p.url === 'function' ? await p.url() : t.url).hostname; } catch {}
    hosts.push(h);
  }
  const i = hosts.findIndex(h => /(^|\\.)mail\\.163\\.com$/.test(h));
  out = { pages: tabs.length, page163: i >= 0 };
  if (i >= 0) {
    const t = tabs[i];
    const page = t.page || t;
    out = { ...out, ...(await page.evaluate(${pageProbe.toString()})) };
  }
  check(out, 'out');
} catch (e) {
  out = { error: String(e && e.message || e).replace(/[^A-Za-z0-9_:.\\-]/g, '_').slice(0, 40) };
} finally {
  await task.handOff();
}
console.log('M3X8_STRUCT ' + JSON.stringify(out));
`;
process.stdout.write(source);
