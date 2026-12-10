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
// Write a draft (opens the composer if needed, never sends). Build this with
// pack.mjs, which encodes attachments and splits them across scripts when one
// script would pass 64 KiB; run each script in turn, the composer is reused:
//   node docs/ego-webmail/pack.mjs --action compose --space 18 \
//     --subject-file s.txt --body-file b.txt --out out/ guide.md notes.md
//   -> out/compose-1.mjs (guide.md), out/compose-2.mjs (notes.md)
// Send, once sending is authorized (procedure §1); list every attachment name so the
// precheck can see them all (no content needed):
//   const PARAMS = { action: 'send', spaceId: 18, subject: 'Notes', body: 'Hi\nBye',
//     attachments: [{ name: 'guide.md' }, { name: 'notes.md' }] };
// Recipients are typed by the user; the template only counts them.
//
// Results (ok:false carries `error`):
//   bad_params {field}        PARAMS failed validation; nothing touched
//   user_has_control          the Space is the user's; hand-back is needed
//   not_logged_in {probe}     sign-in page; ask the user to log in
//   ambiguous {what}          two tabs/composers/send controls; narrow it down
//   unsupported {missing}     a control was not found; write your own script
//   attachment_failed {name, reason: sha256|upload_error|timeout}
//   precheck_failed {reasons, probe}   send checked the page and did NOT click
//   script_error {stage}      unexpected exception at that stage
// send ok:true has sent: true | false | 'unknown'. On 'unknown' do not send
// again: report the signals and let the user check the Sent folder.
//
// === M3X8 PARAMS BEGIN ===
const PARAMS = {
  action: 'probe',
  spaceId: 0,
};
// === M3X8 PARAMS END ===

import { createHash } from 'node:crypto';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { gunzipSync } from 'node:zlib';

// === M3X8 SITES BEGIN ===
// Overlays add to the generic layer; they never replace it. A selector here
// is tried first and the generic layer still runs when it finds nothing.
// loggedInHint.loggedOut: a visible match means the sign-in form is showing
// (163 puts it in a cross-origin iframe, so no password field is visible).
const SITES = [
  {
    id: 'netease', hosts: ['mail.163.com', 'mail.126.com', 'mail.yeah.net'], verified: 'untested',
    words: { compose: ['写 信'] },
    recipient: { field: '.js-component-emailcontainer input.nui-editableAddr-ipt', container: '.js-component-emailcontainer', chip: '.js-component-emailblock' },
    editor: { iframe: 'iframe.APP-editor-iframe' },
    file: { selector: 'input[type=file][multiple]' },
    draft: { scope: '.nui-toolbar[role="toolbar"]' },
    send: { duplicates: 'top-bottom' },
    signals: { success: ['发送成功'], failure: ['发送失败'], dialog: ['.nui-msgbox'], upload: { busy: ['上传中'], fail: ['上传失败', '服务器连接错误'] } },
    loggedInHint: { loggedOut: ['iframe[id^="x-URS-iframe"]', 'iframe[src*="dl.reg.163.com"]'] },
    notes: '收件人、抄送、密送三行结构相同，标签在输入框上方第 5 层，靠 recipient.field 取第一行；正文 iframe 的 body 可编辑；发送按钮上下各一个；登录表单在跨域 iframe 中。选择器按第 9 步只读探查填写',
  },
  { id: 'qq', hosts: ['mail.qq.com', 'wx.mail.qq.com'], verified: 'untested', notes: '正文在 iframe 中' },
  { id: 'gmail', hosts: ['mail.google.com'], verified: 'untested', notes: '收件人为 chip；发送按钮 aria-label 带快捷键后缀' },
  { id: 'outlook', hosts: ['outlook.live.com', 'outlook.office.com'], verified: 'untested', notes: '写信在阅读窗格内，可能同时存在多个草稿窗格' },
];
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
  uploadRetry: ['续传', '重试', '重新上传', 'Retry'],
  saved: ['已保存', '保存成功', /*M:saved-163*/'成功保存', /*/M*/'Saved', 'Draft saved'],
  success: ['发送成功', '已发送', '邮件已发送', 'Message sent', 'Sent'],
  failure: ['发送失败', 'Failed to send', "couldn't be sent"],
  dialog: ['[role=dialog]', '[role=alertdialog]', '.nui-msgbox'],
};
const SITE_KEYS = ['id', 'hosts', 'verified', 'words', 'recipient', 'send', 'editor', 'file', 'draft', 'signals', 'loggedInHint', 'notes'];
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
      !Array.isArray(s.hosts) || s.hosts.some(h => typeof h !== 'string') || typeof s.verified !== 'string' ||
      s.draft !== undefined && (!isPlain(s.draft) || Object.keys(s.draft).some(k => k !== 'scope') ||
        typeof s.draft.scope !== 'string' || !s.draft.scope.trim())) throw new Error('sites');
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
  const sg = site?.signals ?? {};
  const add = {
    ...site?.words, success: sg.success, failure: sg.failure, dialog: sg.dialog,
    uploadBusy: sg.upload?.busy, uploadFail: sg.upload?.fail, uploadRetry: sg.upload?.retry,
  };
  for (const [k, list] of Object.entries(add)) if (list) w[k] = [...new Set([...(w[k] ?? []), ...list])];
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
// the attachment names it was given. With a.count it returns how many visible
// elements carry one of the words in W[a.count]. With a.want it returns the
// click point of that control, focuses and selects a text control ('subject',
// 'body'), or returns the file input element itself ('file').
function m3x8Scan(a) {
  const W = a.words;
  const low = s => String(s ?? '').replace(/[\s ​-‏‪-‮]+/g, '').toLowerCase();
  const norm = s => String(s ?? '').replace(/\r\n?/g, '\n').replace(/ /g, ' ')
    .split('\n').map(l => l.trimEnd()).join('\n').trim();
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
  const ownText = e => [...e.childNodes].filter(n => n.nodeType === 3).map(n => n.data).join('');
  const point = el => {
    el.scrollIntoView({ block: 'center' });
    const r = el.getBoundingClientRect();
    return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
  };
  // Signal counts. Short words ('Sent', '已发送') are also folder names, so
  // they must be an element's whole text; longer phrases match as substrings.
  if (a.count === 'dialog') return all(document, W.dialog.join(',')).filter(shown).length;
  if (a.count) {
    const short = w => /^[a-z]{1,4}$/.test(low(w)) || low(w).length <= 3;
    const exact = W[a.count].filter(short), part = W[a.count].filter(w => !short(w));
    return all(document, '*').filter(e => { const t = ownText(e); return shown(e) && (hit(t, exact) || has(t, part)); }).length;
  }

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
    // A site's recipient.field wins; the first match is the to row (163's to,
    // cc and bcc rows are built alike and the to row comes first).
    if (kind === 'to' && a.site?.recipient?.field) {
      const f = all(root, a.site.recipient.field).filter(shown);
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
  const hint = a.site?.loggedInHint?.loggedOut;
  const pw = all(document, 'input[type=password]').some(shown) || !!hint?.length && all(document, hint.join(',')).some(shown);
  const entries = buttons(document, 'compose');
  if (a.want === 'compose') return entries.length ? point(entries[0]) : null;
  const out = {
    composers: roots.length, loggedIn: !(pw && !entries.length && !roots.length), hasCompose: entries.length > 0,
    recipientCount: 0, subjectLength: 0, bodyLength: 0, attachments: [], sendCount: 0, missing: [],
    subjectMatches: false, bodyMatches: false, hasFile: false,
  };
  if (roots.length !== 1) return a.want ? null : out;
  const root = roots[0];

  const subject = subjects.find(s => root.contains(s));
  out.subjectLength = String(subject.value ?? '').length;
  out.subjectMatches = subject.value === a.subject;
  const editor = editors(root, subjects)[0];
  if (editor) {
    const text = norm(editor.text());
    out.bodyLength = text.length;
    // Editors read an empty paragraph back as extra line breaks (163 turns
    // each blank line into two), so runs of line breaks compare as one.
    const flat = s => s.replace(/\n+/g, '\n');
    out.bodyMatches = flat(text).includes(flat(norm(a.body)));
  } else out.missing.push('body');
  const file = all(root, 'input[type=file]')[0] || (a.site?.file?.selector && document.querySelector(a.site.file.selector)) || null;
  out.hasFile = !!file;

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
    const own = e => ownText(e).includes(name) || (e.getAttribute('title') || '').includes(name);
    const found = all(root, '*').filter(e => own(e) && shown(e));
    if (!found.length) continue;
    // The entry's region: climb at most three levels, never into the root and
    // never into an ancestor that also names another attachment.
    const others = a.names.filter(n => n !== name);
    const region = e => {
      let r = e;
      for (let i = 0; i < 3 && r.parentElement && r.parentElement !== root &&
        !others.some(n => r.parentElement.textContent.includes(n)); i++) r = r.parentElement;
      return r;
    };
    const busy = found.some(e => {
      const r = region(e);
      return all(r, 'progress,[role=progressbar]').some(shown) || has(r.textContent, W.uploadBusy);
    });
    // A retry link or button beside the entry means the upload failed,
    // whatever the failure text says.
    const failed = found.some(e => {
      const r = region(e);
      return has(r.textContent, W.uploadFail) || all(r, 'a,' + BTN).some(x => shown(x) && hit(x.textContent, W.uploadRetry));
    });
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
  if (!a.want) return out;

  if (a.want === 'file') return file;
  if (a.want === 'send') return sends.length ? point(sends[0]) : null;
  if (a.want === 'draft') {
    const inRoot = buttons(root, 'draft');
    if (inRoot.length) return point(inRoot[0]);
    const selector = a.site?.draft?.scope;
    if (!selector) return null;
    /*M:draft-scope-search*/
    const visibleScopes = scope => [ ...(scope.matches(selector) ? [scope] : []), ...all(scope, selector) ].filter(shown);
    /*/M*/
    /*M:draft-scope-fallback*/
    for (let scope = root; scope; scope = scope.parentElement) {
      const found = visibleScopes(scope);
      if (!found.length) {
        if (scope === document.body) break;
        continue;
      }
      if (found.length !== 1) return null;
      const drafts = buttons(found[0], 'draft');
      return drafts.length ? point(drafts[0]) : null;
    }
    return null;
    /*/M*/
  }
  if (a.want === 'subject') { subject.focus(); subject.select(); return true; }
  if (a.want !== 'body' || !editor) return null;
  if (editor.el.tagName === 'IFRAME') {
    const d = editor.el.contentDocument;
    d.body.focus();
    d.getSelection().selectAllChildren(d.body);
  } else if (editor.el.tagName === 'TEXTAREA') {
    editor.el.focus();
    editor.el.select();
  } else {
    editor.el.focus();
    getSelection().selectAllChildren(editor.el);
  }
  return true;
}

const scanArgs = (site, extra) => ({
  site, words: wordsFor(site), names: P.attachments.map(x => x.name), subject: P.subject, body: P.body, ...extra,
});
const scanPage = (page, site, extra) => inPage(page, m3x8Scan, scanArgs(site, extra));
const sleep = ms => new Promise(r => setTimeout(r, ms));

// click sends a trusted left click at a viewport point.
async function click(page, at) {
  for (const type of ['mouseMoved', 'mousePressed', 'mouseReleased']) {
    await page.cdp('Input.dispatchMouseEvent', { type, x: at.x, y: at.y, button: type === 'mouseMoved' ? 'none' : 'left', clickCount: 1 });
  }
}

async function press(page, key, code, keyCode, text) {
  await page.cdp('Input.dispatchKeyEvent', { type: 'keyDown', key, code, windowsVirtualKeyCode: keyCode, ...(text ? { text } : {}) });
  await page.cdp('Input.dispatchKeyEvent', { type: 'keyUp', key, code, windowsVirtualKeyCode: keyCode });
}

// write selects the whole field and replaces it: text by insertText, line
// breaks by Enter, so the editor builds its own paragraphs.
async function write(page, site, want, text) {
  if (await scanPage(page, site, { want }) !== true) throw new Error(want);
  if (!text) { await press(page, 'Backspace', 'Backspace', 8); return; }
  const lines = text.split('\n');
  for (let i = 0; i < lines.length; i++) {
    if (i) await press(page, 'Enter', 'Enter', 13, '\r');
    if (lines[i]) await page.cdp('Input.insertText', { text: lines[i] });
  }
}

// waitUpload polls the attachment entry until it shows as uploaded on two
// checks in a row, shows a failure, or the timeout passes.
async function waitUpload(page, site, name) {
  /*M:upload-wait*/
  let streak = 0;
  for (let t = 0; t < P.uploadTimeoutSec * 2; t++) {
    const at = (await scanPage(page, site)).attachments.find(x => x.name === name);
    if (at?.failed) return 'upload_error';
    streak = at?.uploaded ? streak + 1 : 0;
    if (streak >= 2) return true;
    await sleep(500);
  }
  return 'timeout';
  /*/M*/
}

// compose can be run again on the same composer: it reuses an open composer,
// leaves a subject or body that already matches, and skips attachments that
// are already listed, so attachments too large for one script go in batches.
async function compose(page, site, provider, scan) {
  let opened = false;
  if (!scan.composers) {
    const at = scan.hasCompose ? await scanPage(page, site, { want: 'compose' }) : null;
    if (!at) return fail('unsupported', { missing: ['compose'] });
    await click(page, at);
    opened = true;
    for (let i = 0; i < 20 && !scan.composers; i++) { await sleep(250); scan = await scanPage(page, site); }
    if (!scan.composers) return fail('unsupported', { missing: ['compose'] });
  }
  if (scan.composers > 1) return fail('ambiguous', { what: 'composer' });
  const missing = [...scan.missing.filter(m => m === 'body'), ...(P.attachments.length && !scan.hasFile ? ['file'] : [])];
  if (missing.length) return fail('unsupported', { missing });
  if (scan.sendCount > 1) return fail('ambiguous', { what: 'send' });

  const files = [];
  for (const x of P.attachments) {
    let data;
    try { data = gunzipSync(Buffer.from(x.gzb64, 'base64')); } catch { data = null; }
    if (!data || createHash('sha256').update(data).digest('hex') !== x.sha256) {
      return fail('attachment_failed', { name: x.name, reason: 'sha256' });
    }
    files.push({ name: x.name, data });
  }

  const wrote = { subject: !scan.subjectMatches, body: !scan.bodyMatches };
  if (wrote.subject) await write(page, site, 'subject', P.subject);
  if (wrote.body) await write(page, site, 'body', P.body);

  stage = 'upload';
  const uploadedNow = [];
  const dir = files.length ? await mkdtemp(join(tmpdir(), 'm3x8-')) : null;
  try {
    for (const f of files) {
      const now = (await scanPage(page, site)).attachments.find(x => x.name === f.name);
      if (now?.failed) return fail('attachment_failed', { name: f.name, reason: 'upload_error' });
      if (now) continue;
      const path = join(dir, f.name);
      await writeFile(path, f.data);
      const input = await page.cdp('Runtime.evaluate', {
        expression: `(${m3x8Scan.toString()})(${JSON.stringify(scanArgs(site, { want: 'file' }))})`, returnByValue: false,
      });
      if (!input?.result?.objectId) return fail('unsupported', { missing: ['file'] });
      await page.cdp('DOM.setFileInputFiles', { files: [path], objectId: input.result.objectId });
      uploadedNow.push(f.name);
      const done = await waitUpload(page, site, f.name);
      if (done !== true) return fail('attachment_failed', { name: f.name, reason: done });
    }
  } finally {
    if (dir) await rm(dir, { recursive: true, force: true });
  }

  stage = 'draft';
  let draftSaved = false;
  if (P.saveDraft) {
    const at = await scanPage(page, site, { want: 'draft' });
    if (!at) draftSaved = 'unavailable';
    else {
      const base = await scanPage(page, site, { count: 'saved' });
      await click(page, at);
      draftSaved = 'unknown';
      for (let i = 0; i < 20; i++) {
        await sleep(500);
        if (await scanPage(page, site, { count: 'saved' }) > base) { draftSaved = true; break; }
      }
    }
  }
  return { ok: true, action: 'compose', opened, wrote, uploadedNow, draftSaved, probe: probeOf(await scanPage(page, site), provider) };
}

const signals = async (page, site) => ({
  success: await scanPage(page, site, { count: 'success' }),
  failure: await scanPage(page, site, { count: 'failure' }),
  dialog: await scanPage(page, site, { count: 'dialog' }),
});

// send checks the composer against PARAMS, clicks the one send control once,
// then polls every second for up to 20 s for signals that were not there
// before the click. It never clicks twice and never clicks inside a dialog.
async function send(page, site, provider, scan) {
  const probe = probeOf(scan, provider);
  if (!scan.composers) return fail('precheck_failed', { reasons: ['composer_closed'], probe });
  const reasons = [];
  if (scan.recipientCount < 1) reasons.push('no_recipient');
  if (!scan.subjectMatches) reasons.push('subject_mismatch');
  if (!scan.bodyMatches) reasons.push('body_mismatch');
  if (scan.attachments.length !== P.attachments.length) reasons.push('attachments_mismatch');
  else if (scan.attachments.some(x => !x.uploaded)) reasons.push('attachment_not_uploaded');
  /*M:single-send*/
  if (scan.sendCount !== 1) reasons.push('send_control_count');
  /*/M*/
  const count = reasons.includes('send_control_count') ? { sendCount: scan.sendCount } : {};
  /*M:no-click-on-fail*/
  if (reasons.length) return fail('precheck_failed', { reasons, ...count, probe });
  /*/M*/
  const at = await scanPage(page, site, { want: 'send' });
  if (!at) return fail('precheck_failed', { reasons: ['send_control_count'], sendCount: 0, probe });

  const base = await signals(page, site);
  await click(page, at);
  stage = 'poll';
  /*M:poll-20s*/
  const limit = 20;
  /*/M*/
  let now = base, sent = 'unknown', waitedSec = 0;
  while (waitedSec < limit) {
    await sleep(1000);
    waitedSec++;
    now = await signals(page, site);
    if (now.success > base.success) { sent = true; break; }
    if (now.failure > base.failure) { sent = false; break; }
    if (now.dialog > base.dialog) break;
  }
  const after = await scanPage(page, site);
  return {
    ok: true, action: 'send', sent, waitedSec,
    signals: {
      success: now.success > base.success, failure: now.failure > base.failure,
      dialog: now.dialog > base.dialog, composerGone: after.composers === 0,
    },
  };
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
  if (P.action === 'compose') return compose(page, site, provider, scan);
  return send(page, site, provider, scan);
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
