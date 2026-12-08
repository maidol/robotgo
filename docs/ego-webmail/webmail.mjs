// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.
//
// m3x8 webmail template for ego_script: probe, compose, send.
//
// Use: submit this whole file as the ego_script source; change only the PARAMS
// block. Keys left out take the defaults in DEFAULTS below. The script prints
// one line, `M3X8_RESULT {json}`, which ego_script_status shows in stderr.
// Output is limited to booleans, counts, lengths, attachment names and the
// site id: no page text, field values, addresses or account names.
//
// Example, read the page state of TaskSpace 18:
//   const PARAMS = { action: 'probe', spaceId: 18 };
//
// === M3X8 PARAMS BEGIN ===
const PARAMS = {
  action: 'probe',
  spaceId: 0,
};
// === M3X8 PARAMS END ===

// === M3X8 SITES BEGIN ===
const SITES = [];
// === M3X8 SITES END ===

const DEFAULTS = {
  action: 'probe', spaceId: 0, tab: '', site: 'auto', subject: '', body: '',
  attachments: [], saveDraft: true, uploadTimeoutSec: 60,
};
const P = { ...DEFAULTS, ...PARAMS };
const ACTIONS = ['probe', 'compose', 'send'];
const WORDS = {
  compose: ['写信', '撰写', '新邮件', 'Compose', 'New mail', 'New message'],
  send: ['发送', 'Send'],
  subject: ['主题', 'Subject'],
  to: ['收件人', 'To'],
  draft: ['存草稿', '保存草稿', 'Save draft'],
  uploadBusy: ['上传中', 'Uploading'],
  uploadFail: ['上传失败', 'Upload failed'],
};
const SITE_KEYS = ['id', 'hosts', 'verified', 'words', 'recipient', 'send', 'editor', 'file', 'signals', 'loggedInHint', 'notes'];
const STAGES = ['params', 'sites', 'space', 'scan', 'compose', 'upload', 'draft', 'send', 'poll', 'emit'];
const ERRORS = ['bad_params', 'user_has_control', 'not_logged_in', 'ambiguous', 'unsupported',
  'attachment_failed', 'precheck_failed', 'script_error'];
const MISSING = ['compose', 'subject', 'body', 'recipient', 'send', 'file'];
const REASONS = ['no_recipient', 'subject_mismatch', 'body_mismatch', 'attachments_mismatch',
  'attachment_not_uploaded', 'send_control_count', 'composer_closed'];

let stage = 'params';
const fail = (error, extra = {}) => ({ ok: false, action: ACTIONS.includes(P.action) ? P.action : null, error, ...extra });

function checkParams(p) {
  for (const k of Object.keys(PARAMS)) if (!(k in DEFAULTS)) return 'params';
  if (!ACTIONS.includes(p.action)) return 'action';
  if (!Number.isSafeInteger(p.spaceId) || p.spaceId <= 0) return 'spaceId';
  if (typeof p.tab !== 'string') return 'tab';
  if (p.site !== 'auto' && p.site !== 'generic' && !SITES.some(s => s.id === p.site)) return 'site';
  if (typeof p.subject !== 'string') return 'subject';
  if (typeof p.body !== 'string') return 'body';
  if (!Array.isArray(p.attachments)) return 'attachments';
  for (const a of p.attachments) {
    if (!a || typeof a.name !== 'string' || !a.name || a.name.length > 128 || /[\\/]|\.\./.test(a.name)) return 'attachments';
    if (p.action === 'compose' && (typeof a.gzb64 !== 'string' || !/^[0-9a-f]{64}$/.test(a.sha256 ?? ''))) return 'attachments';
  }
  if (new Set(p.attachments.map(a => a.name)).size !== p.attachments.length) return 'attachments';
  if (typeof p.saveDraft !== 'boolean') return 'saveDraft';
  if (!Number.isFinite(p.uploadTimeoutSec) || p.uploadTimeoutSec <= 0 || p.uploadTimeoutSec > 600) return 'uploadTimeoutSec';
  return '';
}

// checkSites keeps SITES pure data: known keys, no functions, unique ids.
function checkSites() {
  const ids = new Set();
  for (const s of SITES) {
    if (JSON.stringify(s) !== JSON.stringify(JSON.parse(JSON.stringify(s)))) throw new Error('sites');
    if (Object.keys(s).some(k => !SITE_KEYS.includes(k)) || typeof s.id !== 'string' || ids.has(s.id) ||
      !Array.isArray(s.hosts) || s.hosts.some(h => typeof h !== 'string') || typeof s.verified !== 'string') throw new Error('sites');
    ids.add(s.id);
  }
}

function pickSite(host) {
  if (P.site === 'generic') return null;
  if (P.site !== 'auto') return SITES.find(s => s.id === P.site) ?? null;
  return SITES.find(s => s.hosts.some(h => host === h || host.endsWith('.' + h))) ?? null;
}

function wordsFor(site) {
  const w = structuredClone(WORDS);
  for (const [k, list] of Object.entries(site?.words ?? {})) w[k] = [...(w[k] ?? []), ...list];
  return w;
}

async function inPage(page, fn, arg) {
  const r = await page.cdp('Runtime.evaluate', {
    expression: `(${fn.toString()})(${JSON.stringify(arg ?? null)})`, returnByValue: true, awaitPromise: true,
  });
  if (r?.exceptionDetails) throw new Error('page');
  return r?.result?.value;
}

// m3x8Scan runs inside the page. It returns only counts, lengths, booleans and
// the attachment names it was given.
function m3x8Scan(a) {
  const W = a.words;
  const low = s => String(s ?? '').replace(/[\s ​-‏‪-‮]+/g, '').toLowerCase();
  const nameOf = s => low(s).replace(/[(（].*$/, '').replace(/[:：]$/, '');
  const hit = (s, list) => { const n = nameOf(s); return !!n && list.some(w => low(w) === n); };
  const has = (s, list) => { const n = low(s); return list.some(w => n.includes(low(w))); };
  const shown = el => {
    if (!el || !el.isConnected || !el.getClientRects().length) return false;
    const st = el.ownerDocument.defaultView.getComputedStyle(el);
    return st.visibility !== 'hidden' && st.display !== 'none' && !el.closest('[aria-hidden="true"]') && !el.disabled;
  };
  const all = (root, sel) => [...root.querySelectorAll(sel)];
  const inner = els => els.filter(e => !els.some(o => o !== e && e.contains(o)));
  const outer = els => els.filter(e => !els.some(o => o !== e && o.contains(e)));
  const by = el => (el.getAttribute('aria-labelledby') || '').split(/\s+/)
    .map(id => (id && document.getElementById(id)?.textContent) || '').join('');
  const BTN = 'button,[role=button],[role=menuitem],input[type=button],input[type=submit]';
  const FIELD = 'input:not([type]),input[type=text],input[type=email],input[type=search],textarea,[role=combobox]';

  // Clickable controls: role + name, then aria-label/title, then visible text.
  function buttons(root, kind) {
    const list = W[kind];
    const plain = e => !e.querySelector('input,textarea,[contenteditable]');
    const layers = [
      () => all(root, BTN).filter(e => hit(e.getAttribute('aria-label') || by(e) || e.value || e.textContent, list)),
      () => all(root, '[aria-label],[title]').filter(e => plain(e) && hit(e.getAttribute('aria-label') || e.getAttribute('title'), list)),
      () => inner(all(root, 'li,a,span,div,b,strong,td').filter(e => hit(e.textContent, list))),
    ];
    for (const layer of layers) { const f = outer(layer().filter(shown)); if (f.length) return f; }
    return [];
  }

  // Text fields: aria name, title, placeholder, name attribute, then label text.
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
    const layers = [
      e => hit(e.getAttribute('aria-label') || by(e), list),
      e => hit(e.getAttribute('title'), list),
      e => hit(e.getAttribute('placeholder'), list),
      e => names.includes(low(e.getAttribute('name'))),
      e => hit([...(e.labels || [])].map(l => l.textContent).join(''), list) || near(e),
    ];
    const seen = all(root, FIELD).filter(shown);
    for (const layer of layers) { const f = seen.filter(layer); if (f.length) return f; }
    return [];
  }

  // Body editors: iframe in design mode or with an editable body, then
  // contenteditable, then textarea.
  function editors(root, skip) {
    const frames = all(root, a.site?.editor?.iframe || 'iframe').filter(shown).flatMap(f => {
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
      if (base && buttons(n, 'send').length) return n;
    }
    return base;
  }
  const roots = [...new Set(subjects.map(rootFor).filter(Boolean))];
  const pw = all(document, 'input[type=password]').some(shown);
  const hasCompose = buttons(document, 'compose').length > 0;
  const out = {
    composers: roots.length, loggedIn: !(pw && !hasCompose && !roots.length), hasCompose,
    recipientCount: 0, subjectLength: 0, bodyLength: 0, attachments: [], sendCount: 0, missing: [],
  };
  if (roots.length !== 1) return out;
  const root = roots[0];

  const subject = subjects.find(s => root.contains(s));
  out.subjectLength = String(subject.value ?? '').length;
  const editor = editors(root, subjects)[0];
  if (editor) out.bodyLength = String(editor.text() ?? '').replace(/\r\n?/g, '\n').replace(/ /g, ' ').trim().length;
  else out.missing.push('body');

  const to = fields(root, 'to').find(e => e !== subject);
  if (to) {
    let box = a.site?.recipient?.container ? to.closest(a.site.recipient.container) : null;
    for (let n = to.parentElement, i = 0; !box && n && n !== root && i < 4; n = n.parentElement, i++) {
      if ([...n.children].some(c => !c.contains(to) && hit(c.textContent, W.to))) box = n;
    }
    box ||= to.parentElement;
    let chips = [];
    /*M:chip-count*/
    chips = all(box, a.site?.recipient?.chip || '[role=option],[role=listitem],[data-email],[data-address]');
    if (!a.site?.recipient?.chip) {
      chips = chips.concat(all(box, '*').filter(e => !e.children.length && /@/.test((e.textContent || '') + (e.getAttribute('title') || ''))));
    }
    chips = outer([...new Set(chips)].filter(e => e !== to && !e.contains(to) && shown(e)));
    /*/M*/
    const typed = String(to.value ?? '').split(/[,;，；]/).map(s => s.trim())
      .filter(s => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(s)).length;
    out.recipientCount = chips.length + typed;
  } else out.missing.push('recipient');

  for (const name of a.names) {
    const own = e => [...e.childNodes].some(n => n.nodeType === 3 && n.data.includes(name)) || (e.getAttribute('title') || '').includes(name);
    const entries = all(root, '*').filter(e => own(e) && shown(e));
    if (!entries.length) continue;
    const region = e => e.parentElement?.parentElement || e;
    const busy = entries.some(e => {
      const r = region(e);
      return all(r, 'progress,[role=progressbar]').some(shown) || has(r.textContent, W.uploadBusy);
    });
    const failed = entries.some(e => has(region(e).textContent, W.uploadFail));
    out.attachments.push({ name, uploaded: !busy && !failed, failed });
  }

  let sends = buttons(root, 'send');
  if (sends.length === 2 && a.site?.send?.duplicates === 'top-bottom') {
    const box = root.getBoundingClientRect();
    const mid = box.top + box.height / 2;
    const [x, y] = sends.map(e => e.getBoundingClientRect());
    const same = nameOf(sends[0].getAttribute('aria-label') || sends[0].textContent) ===
      nameOf(sends[1].getAttribute('aria-label') || sends[1].textContent);
    if (same && ((x.top < mid) !== (y.top < mid))) sends = [x.top < y.top ? sends[0] : sends[1]];
  }
  out.sendCount = sends.length;
  if (!sends.length) out.missing.push('send');
  return out;
}

async function scanPage(page, site) {
  return inPage(page, m3x8Scan, { site, words: wordsFor(site), names: P.attachments.map(x => x.name) });
}

function probeOf(scan, provider) {
  return {
    provider, loggedIn: scan.loggedIn, composeOpen: scan.composers > 0, recipientCount: scan.recipientCount,
    subjectLength: scan.subjectLength, bodyLength: scan.bodyLength,
    attachments: scan.attachments.map(x => ({ name: x.name, uploaded: x.uploaded })),
  };
}

async function main() {
  const bad = checkParams(P);
  if (bad) return fail('bad_params', { field: bad });
  stage = 'sites';
  checkSites();
  stage = 'space';
  const spaces = (await listTaskSpaces()).filter(s => s.id === P.spaceId);
  if (spaces.length !== 1) return fail('bad_params', { field: 'spaceId' });
  if (spaces[0].ownership !== 'agent') return fail('user_has_control');
  const tabs = (await (await taskSpace(P.spaceId)).tabs()).filter(t => !P.tab || t.label === P.tab);
  if (tabs.length > 1) return fail('ambiguous', { what: 'tab' });
  if (!tabs.length || !tabs[0].page) return fail('bad_params', { field: 'tab' });
  const page = tabs[0].page;

  stage = 'scan';
  const site = pickSite(String(await inPage(page, () => location.hostname)));
  const provider = site?.id ?? 'generic';
  const scan = await scanPage(page, site);
  if (scan.composers > 1) return fail('ambiguous', { what: 'composer' });
  const probe = probeOf(scan, provider);
  if (!probe.loggedIn) return P.action === 'probe' ? { ok: true, action: 'probe', probe } : fail('not_logged_in', { probe });
  const missing = scan.composers ? scan.missing : (scan.hasCompose ? [] : ['compose']);
  if (P.action === 'probe') {
    if (missing.length) return fail('unsupported', { missing });
    if (scan.sendCount > 1) return fail('ambiguous', { what: 'send' });
    return { ok: true, action: 'probe', probe };
  }
  stage = P.action;
  throw new Error('not implemented');
}

// emit checks every key and value against the output whitelist; anything
// else turns the whole result into script_error at stage emit.
const isPlain = v => v !== null && typeof v === 'object' && Object.getPrototypeOf(v) === Object.prototype;
const BOOL = ['ok', 'loggedIn', 'composeOpen', 'uploaded', 'opened', 'subject', 'body', 'success', 'failure', 'dialog', 'composerGone'];
const INT = ['recipientCount', 'subjectLength', 'bodyLength', 'sendCount', 'waitedSec'];
const ENUM = {
  action: [...ACTIONS, null], error: ERRORS, what: ['tab', 'composer', 'send'], reason: ['sha256', 'upload_error', 'timeout'],
  sent: [true, false, 'unknown'], draftSaved: [true, false, 'unknown', 'unavailable'], stage: STAGES,
  field: [...Object.keys(DEFAULTS), 'params'],
};
const LIST = { missing: MISSING, reasons: REASONS };
function clean(v, key) {
  if (BOOL.includes(key)) return typeof v === 'boolean';
  if (INT.includes(key)) return Number.isSafeInteger(v) && v >= 0;
  if (Object.hasOwn(ENUM, key)) return ENUM[key].includes(v);
  if (Object.hasOwn(LIST, key)) return Array.isArray(v) && v.every(x => LIST[key].includes(x));
  if (['probe', 'wrote', 'signals'].includes(key)) return isPlain(v) && Object.entries(v).every(([k, x]) => clean(x, k));
  if (key === 'attachments') return Array.isArray(v) && v.every(x => isPlain(x) && Object.entries(x).every(([k, y]) => clean(y, k)));
  if (key === 'uploadedNow') return Array.isArray(v) && v.every(x => clean(x, 'name'));
  if (key === 'name') return Array.isArray(P.attachments) && P.attachments.some(x => x?.name === v);
  if (key === 'provider') return v === 'generic' || SITES.some(s => s.id === v);
  return false;
}
function emit(r) {
  const ok = isPlain(r) && Object.entries(r).every(([k, v]) => clean(v, k));
  console.log('M3X8_RESULT ' + JSON.stringify(ok ? r : fail('script_error', { stage: 'emit' })));
}

let result;
try { result = await main(); } catch { result = fail('script_error', { stage }); }
emit(result);
