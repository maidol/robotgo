// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.
//
// ego-structure-probe.mjs prints an ego_script source that maps the structure
// of an open 163 compose window, for aligning the netease overlay and
// fixtures/netease.html. Run it only on a Space the user has handed back:
//
//   node docs/ego-webmail/test/ego-structure-probe.mjs <spaceId>
//
// Offline mirror check (read-only, uses the existing local fixture harness):
//
//   node docs/ego-webmail/test/ego-structure-probe.mjs --offline
//
// The live script takes the Space over, reads the page, optionally clicks the
// first template-matched save-draft control once, hands the Space back and
// prints one line `M3X8_STRUCT {json}`. Page text is compared in-page only;
// output contains bounded structure and counts, never text or field values.

import assert from 'node:assert/strict';

const KEYS = new Set([
  'entry','loggedOut','composer','root','sends','subject','to','iframes','files','fileOutside',
  'blockClasses','groups','tag','cls','role','type','aria','visible','chain','half','label','box','field','sameOrigin',
  'designMode','bodyEditable','bodyCls','multiple','n','pages','page163','error',
  'draftProbe','candidateTotal','visibleCount','hiddenCount','candidates','inTemplateRoot','inProbeRoot',
  'exactDraftWord','inDraftScope','buttonLayer','selectedIsAncestor','templateRootCount','templateRoots','sendCount','sendHalves','topCount','bottomCount',
  'savedBefore','savedAfter','templateSavedBefore','templateSavedAfter','id','count','clickAttempted','clickPerformed','clickReason',
]);
const SAFE = /^[A-Za-z0-9_:.\-]{0,40}$/;
function check(v, path) {
  if (v === null || typeof v === 'boolean' || typeof v === 'number') return;
  if (typeof v === 'string') { if (!SAFE.test(v)) throw new Error('unsafe string at ' + path); return; }
  if (Array.isArray(v)) { v.forEach((x, i) => check(x, path + '[' + i + ']')); return; }
  for (const [k, x] of Object.entries(v)) {
    if (!KEYS.has(k)) throw new Error('key not allowed: ' + path + '.' + k);
    check(x, path + '.' + k);
  }
}

// pageProbe runs in the browser page and returns only a checked data object plus
// a private click point for the host script. The point is never logged.
function pageProbe(allowClick = false) {
  const norm = s => String(s ?? '').replace(/[\s ​-‏‪-‮]+/g, '');
  const low = s => norm(s).toLowerCase();
  const own = el => norm([...el.childNodes].filter(n => n.nodeType === 3).map(n => n.nodeValue).join(''));
  const ownText = el => [...el.childNodes].filter(n => n.nodeType === 3).map(n => n.data).join('');
  const visible = el => {
    const r = el.getBoundingClientRect();
    const cs = getComputedStyle(el);
    return r.width > 0 && r.height > 0 && cs.visibility !== 'hidden' && cs.display !== 'none';
  };
  const shown = el => {
    if (!el || !el.isConnected || !el.getClientRects().length) return false;
    const st = el.ownerDocument.defaultView.getComputedStyle(el);
    return st.visibility !== 'hidden' && st.display !== 'none' && !el.closest('[aria-hidden="true"]') && !el.disabled;
  };
  const safeToken = s => String(s ?? '').replace(/[^A-Za-z0-9_:.\\-]/g, '_').slice(0, 40);
  const cls = el => [...el.classList].map(safeToken);
  const sig = el => ({
    tag: el.tagName.toLowerCase(), cls: cls(el), role: safeToken(el.getAttribute('role')),
    type: safeToken(el.getAttribute('type')), aria: el.hasAttribute('aria-label'), visible: visible(el),
  });
  const chain = (el, stop, n = 4) => {
    const out = [];
    for (let p = el.parentElement; p && out.length < n && p !== stop?.parentElement; p = p.parentElement) out.push(sig(p));
    return out;
  };
  const all = (root, selector) => [...root.querySelectorAll(selector)];
  const inner = els => els.filter(e => !els.some(o => o !== e && e.contains(o)));
  const outer = els => els.filter(e => !els.some(o => o !== e && o.contains(e)));
  const by = el => (el.getAttribute('aria-labelledby') || '').split(/\s+/)
    .map(id => (id && document.getElementById(id)?.textContent) || '').join('');
  const nameOf = s => low(s).replace(/[(（].*$/, '').replace(/[:：]$/, '');
  const hit = (s, list) => { const n = nameOf(s); return !!n && list.some(w => low(w) === n); };
  const has = (s, list) => { const n = low(s); return list.some(w => n.includes(low(w))); };
  const W = {
    send: ['发送', 'Send'], subject: ['主题', 'Subject'], to: ['收件人', 'To'],
    draft: ['存草稿', '保存草稿', 'Save draft'],
    saved: ['已保存', '保存成功', 'Saved', 'Draft saved'],
  };
  const BTN = 'button,[role=button],[role=menuitem],input[type=button],input[type=submit]';
  const FIELD = 'input:not([type]),input[type=text],input[type=email],input[type=search],textarea,[role=combobox]';
  const plain = e => !e.querySelector('input,textarea,[contenteditable]');
  function buttonsWithLayer(root, kind) {
    const list = W[kind];
    const layers = [
      () => all(root, BTN).filter(e => hit(e.getAttribute('aria-label') || by(e) || e.value || e.textContent, list)),
      () => all(root, '[aria-label],[title]').filter(e => plain(e) && hit(e.getAttribute('aria-label') || e.getAttribute('title'), list)),
      () => inner(all(root, 'li,a,span,div,b,strong,td').filter(e => hit(e.textContent, list))),
    ];
    for (let i = 0; i < layers.length; i++) {
      const items = outer(layers[i]().filter(shown));
      if (items.length) return { items, layer: i + 1 };
    }
    return { items: [], layer: null };
  }
  function fields(root, kind) {
    const list = W[kind];
    const names = kind === 'subject' ? ['subject'] : ['to'];
    const near = e => {
      let n = e;
      for (let i = 0; i < 3 && n; i++, n = n.parentElement) {
        let s = n.previousElementSibling;
        for (let j = 0; j < 2 && s; j++, s = s.previousElementSibling) if (hit(s.textContent, list)) return true;
      }
      return false;
    };
    if (kind === 'to') {
      const f = all(root, '.js-component-emailcontainer input.nui-editableAddr-ipt').filter(shown);
      if (f.length) return [f[0]];
    }
    const layers = [
      e => hit(e.getAttribute('aria-label') || by(e), list),
      e => hit(e.getAttribute('title'), list),
      e => hit(e.getAttribute('placeholder'), list),
      e => names.includes(low(e.getAttribute('name'))),
      e => hit([...(e.labels || [])].map(l => l.textContent).join(''), list) || near(e),
    ];
    const seen = all(root, FIELD).filter(shown);
    for (const layer of layers) { const found = seen.filter(layer); if (found.length) return found; }
    return [];
  }
  function editors(root, skip) {
    const frames = all(root, 'iframe.APP-editor-iframe').filter(shown).flatMap(f => {
      try {
        const d = f.contentDocument;
        return d?.body && (d.designMode === 'on' || d.body.isContentEditable) ? [{ el: f, text: () => d.body.innerText }] : [];
      } catch { return []; }
    });
    if (frames.length) return frames;
    const area = e => { const r = e.getBoundingClientRect(); return r.width * r.height; };
    const ce = outer(all(root, '[contenteditable=""],[contenteditable=true],[contenteditable=plaintext-only]').filter(shown))
      .sort((x, y) => (y.getAttribute('role') === 'textbox') - (x.getAttribute('role') === 'textbox') || area(y) - area(x));
    if (ce.length) return ce.map(el => ({ el, text: () => el.innerText }));
    return all(root, 'textarea').filter(t => shown(t) && !skip.includes(t)).map(el => ({ el, text: () => el.value }));
  }
  const subjects = fields(document, 'subject');
  function rootFor(s) {
    let base = null;
    for (let n = s.parentElement; n && n !== document.documentElement; n = n.parentElement) {
      if (subjects.some(o => o !== s && n.contains(o))) break;
      if (!base && editors(n, subjects).length) base = n;
      if (base && buttonsWithLayer(n, 'send').items.length) return n;
    }
    return base;
  }
  const roots = [...new Set(subjects.map(rootFor).filter(Boolean))];
  const allElements = [...document.querySelectorAll('*')];
  const sends = allElements.filter(el => own(el) === '发送' && visible(el));
  const entry = allElements.filter(el => own(el) === '写信' && visible(el));
  const loggedOut = ['iframe[id^="x-URS-iframe"]', 'iframe[src*="dl.reg.163.com"]']
    .map(s => [...document.querySelectorAll(s)].filter(visible).length);

  const saveTerms = ['已保存', '保存成功', '草稿已', '保存于', '保存到', '草稿箱'];
  function savedCounts() {
    const saved = saveTerms.map((word, i) => ({
      id: i + 1,
      count: allElements.filter(el => shown(el) && low(ownText(el)).includes(low(word))).length,
    }));
    const short = w => low(w).length <= 3;
    const exact = W.saved.filter(short), part = W.saved.filter(w => !short(w));
    const templateSaved = allElements.filter(el => {
      const text = ownText(el);
      return shown(el) && (hit(text, exact) || has(text, part));
    }).length;
    return { saved, templateSaved };
  }
  const before = savedCounts();

  // Existing probe root: smallest ancestor containing every visible send
  // label and an iframe. It is deliberately independent of template rootFor.
  let probeRoot = null;
  if (sends.length) {
    probeRoot = sends[0];
    while (probeRoot && !(sends.every(s => probeRoot.contains(s)) && probeRoot.querySelector('iframe'))) {
      probeRoot = probeRoot.parentElement;
    }
  }
  const half = (root, el) => {
    const rr = root.getBoundingClientRect(), r = el.getBoundingClientRect();
    return r.top + r.height / 2 < rr.top + rr.height / 2 ? 'top' : 'bottom';
  };
  const templateRoots = roots.map(r => {
    const found = buttonsWithLayer(r, 'send').items;
    const sendHalves = found.map(el => half(r, el));
    return {
      sendCount: found.length,
      topCount: sendHalves.filter(x => x === 'top').length,
      bottomCount: sendHalves.filter(x => x === 'bottom').length,
      sendHalves,
    };
  });
  const draftByRoot = roots.map(root => buttonsWithLayer(root, 'draft'));
  const draftScopes = allElements.filter(el => el.matches('.nui-toolbar[role="toolbar"]') && shown(el));
  const draftByScope = draftScopes.map(scope => buttonsWithLayer(scope, 'draft'));
  const draftCandidates = allElements.filter(el => low(ownText(el)).includes('草稿'));
  const candidates = draftCandidates.slice(0, 40).map(el => {
    const ancestors = [el];
    for (let p = el.parentElement, i = 0; p && i < 3; p = p.parentElement, i++) ancestors.push(p);
    let selected = null;
    for (const found of draftByScope) {
      selected = ancestors.find(node => found.items.includes(node)) || null;
      if (selected) break;
    }
    return {
      ...sig(el), chain: chain(el, null, 3),
      inTemplateRoot: roots.some(r => r === el || r.contains(el)),
      inProbeRoot: !!probeRoot && (probeRoot === el || probeRoot.contains(el)),
      inDraftScope: draftScopes.some(scope => scope === el || scope.contains(el)),
      exactDraftWord: hit(ownText(el), W.draft),
      buttonLayer: selected ? draftByScope.find(found => found.items.includes(selected))?.layer ?? null : null,
      selectedIsAncestor: !!selected && selected !== el,
    };
  });

  let clickAt = null;
  let clickReason = 'root_count_not_one';
  if (roots.length === 1) {
    const draft = draftByRoot[0];
    if (!draft.items.length) clickReason = 'no_draft_button';
    else if (allowClick) {
      const r = draft.items[0].getBoundingClientRect();
      clickAt = { x: r.left + r.width / 2, y: r.top + r.height / 2 };
      clickReason = 'ready';
    } else clickReason = 'offline_read_only';
  }

  const res = {
    entry: entry.map(el => ({ ...sig(el), chain: chain(el, null, 2) })),
    loggedOut,
    composer: null,
    draftProbe: {
      candidateTotal: draftCandidates.length,
      visibleCount: draftCandidates.filter(visible).length,
      hiddenCount: draftCandidates.filter(el => !visible(el)).length,
      candidates,
      templateRootCount: roots.length,
      templateRoots,
      savedBefore: before.saved,
      savedAfter: before.saved,
      templateSavedBefore: before.templateSaved,
      templateSavedAfter: before.templateSaved,
      clickAttempted: false,
      clickPerformed: false,
      clickReason,
    },
  };
  if (!probeRoot) return { out: res, clickAt };

  const root = probeRoot;
  const rr = root.getBoundingClientRect();
  const probeHalf = el => {
    const r = el.getBoundingClientRect();
    return r.top + r.height / 2 < rr.top + rr.height / 2 ? 'top' : 'bottom';
  };
  const inRoot = [...root.querySelectorAll('*')];
  const labelled = word => inRoot.filter(el => own(el) === word && visible(el)).map(el => {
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
    sends: sends.map(el => ({ ...sig(el), half: probeHalf(el), chain: chain(el, root, 3) })),
    subject: labelled('主题'),
    to: labelled('收件人'),
    iframes,
    files: files.map(f => ({ ...sig(f), multiple: f.multiple, half: probeHalf(f.parentElement || f), chain: chain(f, root, 3) })),
    fileOutside,
    blockClasses: [...blockCls].map(([c, n]) => ({ cls: c, n })),
    groups: [...groups].slice(0, 150).map(([k, n]) => ({ ...JSON.parse(k), n })),
  };
  return { out: res, clickAt };
}

function savedProbe() {
  const norm = s => String(s ?? '').replace(/[\s ​-‏‪-‮]+/g, '');
  const low = s => norm(s).toLowerCase();
  const ownText = el => [...el.childNodes].filter(n => n.nodeType === 3).map(n => n.data).join('');
  const shown = el => {
    if (!el || !el.isConnected || !el.getClientRects().length) return false;
    const st = el.ownerDocument.defaultView.getComputedStyle(el);
    return st.visibility !== 'hidden' && st.display !== 'none' && !el.closest('[aria-hidden="true"]') && !el.disabled;
  };
  const all = [...document.querySelectorAll('*')];
  const words = ['已保存', '保存成功', '草稿已', '保存于', '保存到', '草稿箱'];
  const saved = words.map((word, i) => ({ id: i + 1,
    count: all.filter(el => shown(el) && low(ownText(el)).includes(low(word))).length }));
  const savedWords = ['已保存', '保存成功', 'Saved', 'Draft saved'];
  const nameOf = s => low(s).replace(/[(（].*$/, '').replace(/[:：]$/, '');
  const hit = (s, list) => { const n = nameOf(s); return !!n && list.some(w => low(w) === n); };
  const has = (s, list) => { const n = low(s); return list.some(w => n.includes(low(w))); };
  const short = w => low(w).length <= 3;
  const exact = savedWords.filter(short), part = savedWords.filter(w => !short(w));
  const templateSaved = all.filter(el => {
    const text = ownText(el);
    return shown(el) && (hit(text, exact) || has(text, part));
  }).length;
  return { saved, templateSaved };
}

async function offlineCheck() {
  const { startBrowser } = await import('./harness.mjs');
  const browser = await startBrowser();
  try {
    const tab = await browser.openPage(`http://mail.163.com:${browser.port}/fixtures/netease.html?open`);
    const response = await tab.page.cdp('Runtime.evaluate', {
      expression: `(${pageProbe.toString()})(false)`, returnByValue: true, awaitPromise: true,
    });
    if (response?.exceptionDetails) throw new Error('pageProbe failed in offline fixture');
    const out = response?.result?.value?.out;
    if (!out) throw new Error('offline fixture returned no probe object');
    check(out, 'out');
    const candidates = out.draftProbe.candidates;
    assert.equal(out.draftProbe.templateRootCount, 1);
    assert.ok(candidates.some(c => c.exactDraftWord && !c.inTemplateRoot && c.inProbeRoot && c.inDraftScope && c.buttonLayer !== null));
    process.stdout.write('offline pageProbe fixture assertions: passed\n');
  } finally {
    await browser.close();
  }
}

if (process.argv[2] === '--offline') {
  await offlineCheck();
} else {
  const spaceId = Number(process.argv[2]);
  if (!Number.isInteger(spaceId) || spaceId <= 0) {
    console.error('usage: node ego-structure-probe.mjs <spaceId> | --offline');
    process.exit(1);
  }

  const source = `
const KEYS = new Set(${JSON.stringify([...KEYS])});
const SAFE = /^[A-Za-z0-9_:.\\-]{0,40}$/;
${check.toString()}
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
    const result = await page.evaluate(${pageProbe.toString()}, true);
    out = result.out;
    let clickAt = result.clickAt;
    check(out, 'out');
    if (clickAt) {
      out.draftProbe.clickAttempted = true;
      out.draftProbe.clickReason = 'click_attempted';
      check(out, 'out');
      try {
        await page.mouse.click(clickAt.x, clickAt.y, { label: 'Click save draft once' });
        out.draftProbe.clickPerformed = true;
        out.draftProbe.clickReason = 'clicked_once';
      } catch {
        out.draftProbe.clickReason = 'click_outcome_unknown';
      }
      for (let n = 0; n < 20; n++) {
        await new Promise(resolve => setTimeout(resolve, 500));
        try {
          const after = await page.evaluate(${savedProbe.toString()});
          out.draftProbe.savedAfter = after.saved;
          out.draftProbe.templateSavedAfter = after.templateSaved;
          check(out, 'out');
        } catch {
          out.draftProbe.clickReason = 'post_click_read_failed';
          break;
        }
      }
    }
  }
} catch (e) {
  out = { error: String(e && e.message || e).replace(/[^A-Za-z0-9_:.\\-]/g, '_').slice(0, 40) };
} finally {
  await task.handOff();
}
console.log('M3X8_STRUCT ' + JSON.stringify(out));
`;
  process.stdout.write(source);
}
