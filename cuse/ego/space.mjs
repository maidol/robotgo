// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.
import { rename, writeFile } from 'node:fs/promises';

const identifier = value => typeof value === 'string' && /^[a-zA-Z0-9_-]{1,128}$/.test(value);
// How a read names a button that has no ID; only a click takes it.
const clickable = value => identifier(value) ||
  (typeof value === 'string' && value.startsWith('button=') && value.length > 7 && [...value].length <= 79);
const ok = values => values === undefined ? {status:'ok'} : {status:'ok', values};
const denied = {status:'denied'};
// Fixed codes only: never forward a browser error or page content.
const refuse = reason => ({status:'denied', reason});
const unknown = {status:'outcome_unknown'};
const writes = new Set(['open', 'navigate', 'click', 'fill', 'scroll']);

function webURL(value) {
  try {
    const url = new URL(value);
    return ['http:', 'https:'].includes(url.protocol) && !url.username && !url.password;
  } catch { return false; }
}

const tabLabel = label => typeof label === 'string' && /^p[1-9][0-9]{0,14}$/.test(label);

function managedTab(tabs, label, spaceId) {
  if (!tabLabel(label)) return null;
  const hits = tabs.filter(t => t.label === label);
  if (hits.length !== 1) return null;
  const t = hits[0];
  return typeof t.targetId === 'string' && t.targetId && t.page?.spaceId === spaceId &&
    t.page.label === label && t.page.targetId === t.targetId ? t : null;
}

function tabDisplayURL(value) {
  if (value === 'chrome://newtab/') return value;
  if (typeof value !== 'string') return '';
  try {
    const url = new URL(value);
    if (!['http:', 'https:'].includes(url.protocol)) return '';
    return (url.origin + url.pathname).slice(0,256);
  } catch { return ''; }
}

// Space metadata comes from Ego, never from a page. Recovery uses the
// persisted random title to find a candidate and opens it only by numeric ID.
class SpaceFailure extends Error {}
class Stopped extends Error {}

async function spaceRegistry() {
  let spaces;
  try { spaces = await listTaskSpaces(); }
  catch { throw new SpaceFailure('registry_unavailable'); }
  if (!Array.isArray(spaces)) throw new SpaceFailure('registry_not_array');
  // Report shape only. An unrecognized row is not evidence of absence.
  for (const space of spaces) {
    const id = space?.id;
    // Nonpositive integer IDs cannot match any persisted RobotGo identity.
    if (Number.isSafeInteger(id)) continue;
    if (id == null) throw new SpaceFailure('registry_id_missing');
    if (typeof id === 'number') throw new SpaceFailure('registry_id_invalid_number');
    if (typeof id === 'string' && /^[1-9][0-9]{0,15}$/.test(id) && Number.isSafeInteger(Number(id)))
      throw new SpaceFailure('registry_id_decimal_string');
    throw new SpaceFailure('registry_id_other');
  }
  return spaces;
}

const named = (space, title) => ['name','title','label'].some(k => space[k] === title);

// After Ego restarts it renumbers Spaces, so a saved ID may now belong to a
// Space RobotGo never created. That counts as absence only when exactly one
// row holds the ID and RobotGo's random name is nowhere in the registry.
function occupied(spaces, id, title) {
  const hits = spaces.filter(s => s.id === id);
  return hits.length === 1 && !named(hits[0], title) && !spaces.some(s => named(s, title));
}

async function findSpace(id, title) {
  const spaces = await spaceRegistry();
  const hits = spaces.filter(s => s.id === id);
  if (hits.length === 0 || occupied(spaces, id, title)) return null;
  if (hits.length !== 1 || hits[0].ownership !== 'agent' ||
      !['name','title','label'].some(k => hits[0][k] === title)) throw new SpaceFailure('identity_mismatch');
  let task;
  try { task = await taskSpace(id); }
  catch { throw new SpaceFailure('space_lookup_failed'); }
  if (task?.spaceId !== id) throw new SpaceFailure('space_lookup_mismatch');
  return task;
}

async function requireSpace(id, title) {
  const task = await findSpace(id, title);
  if (task === null) throw new Error('space');
  return task;
}

// A page whose main thread is busy answers no CDP call for tens of seconds. Calls
// made before the action boundary share one budget; spent, they are not sent
// at all. The dropped call is left to end with the process.
const pageBusyMs = 3000;
class PageBusy extends Error {}
const direct = call => call();

function budget(ms) {
  const end = Date.now() + ms;
  return async call => {
    const left = end - Date.now();
    if (left <= 0) throw new PageBusy();
    let timer;
    try {
      return await Promise.race([Promise.resolve().then(call),
        new Promise((_, reject) => { timer = setTimeout(() => reject(new PageBusy()), left); })]);
    } finally { clearTimeout(timer); }
  };
}

// When a load fails, the browser commits its own error page: the tab still
// reports the requested address, and the frame names it in unreachableUrl.
class LoadFailed extends Error {}

async function topFrame(page, within) {
  return (await within(() => page.cdp('Page.getFrameTree'))).frameTree?.frame ?? {};
}

const unreachable = frame => typeof frame?.unreachableUrl === 'string' ? frame.unreachableUrl : '';

// Reports whether a navigation ended on the browser's error page. before is the
// frame seen before it: the error page must be a new document, and an earlier
// error page that reloads itself does not count. Anything unclear is false.
async function navigationFailed(page, before, url, within, wait) {
  if (!before?.id || !before.loaderId) return false;
  try {
    for (;;) {
      const frame = await topFrame(page, within);
      const address = unreachable(frame);
      if (webURL(address) && frame.id === before.id && frame.loaderId && frame.loaderId !== before.loaderId)
        return address === new URL(url).href || address !== unreachable(before);
      if (!wait) return false;
      await within(() => new Promise(resolve => setTimeout(resolve, 50)));
    }
  } catch { return false; }
}

async function pinnedDocument(page, url, within = direct) {
  const frame = async within => {
    const frame = await topFrame(page, within);
    // CDP reports the fragment separately; keep the full URL in the binding.
    if (!frame.id || !frame.loaderId || frame.parentId || typeof frame.url !== 'string') throw new Error('document');
    return {key:JSON.stringify([frame.id,frame.loaderId]), url:frame.url + (frame.urlFragment ?? ''), failed:unreachable(frame) !== ''};
  };
  const first = await frame(within);
  if (first.failed) throw new LoadFailed();
  if (first.url !== url) throw new Error('document');
  const {root} = await within(() => page.cdp('DOM.getDocument', {depth:0}));
  if (root?.nodeType !== 9 || !Number.isSafeInteger(root.backendNodeId) || root.backendNodeId < 1) throw new Error('document');
  const {object} = await within(() => page.cdp('DOM.resolveNode', {backendNodeId:root.backendNodeId}));
  const frameURL = async (within = direct) => {
    const observed = await frame(within);
    if (observed.key !== first.key) throw new Error('document');
    return observed.url;
  };
  const same = async (within = direct) => await frameURL(within) === url;
  // For use after an acknowledged click only: what the frame shows now, and
  // whether that is a new document. One look, so a load cannot slip in between.
  const afterClick = async () => {
    const {key, url} = await frame(direct);
    if (JSON.parse(key)[0] !== JSON.parse(first.key)[0]) throw new Error('document');
    return {url, replaced:key !== first.key};
  };
  if (typeof object?.objectId !== 'string' || !object.objectId || !await same(within)) throw new Error('document');
  return {objectId:object.objectId, same, afterClick};
}

// This fixed function never evaluates caller code or constructs a selector from
// caller input. IDs are discovered on the live page, not configured in advance.
function operate({op, id, text, direction, url, observeClick, find}) {
  if (this !== document || window !== window.top || location.href !== url) return null;
  // A text field's value is never used as a label: it may be private.
  const label = el => (el.getAttribute('aria-label') || el.innerText ||
    (el.tagName === 'INPUT' && el.type === 'button' ? el.value : '') || '').trim();
  const name = el => 'button=' + label(el).replace(/\s+/g, ' ');
  const buttons = () => [...document.querySelectorAll('button,input[type="button" i]')]
    .filter(el => el.type === 'button' && el.getClientRects().length);
  const squeeze = s => s.replace(/\s+/g, ' ').trim();
  // Visible links to other pages, one per address, with the text shown.
  const links = () => [...document.querySelectorAll('a[href]')]
    .filter(el => el.tagName === 'A' && /^https?:$/.test(el.protocol) && el.href.length <= 300 &&
      el.href.split('#')[0] !== location.href.split('#')[0] && el.getClientRects().length && label(el))
    .map(el => [squeeze(label(el)), el.href])
    .filter(([, href], i, all) => all.findIndex(other => other[1] === href) === i);
  if (op === 'read') {
    const found = [...document.querySelectorAll('a[id],button[id],input[id],textarea[id],select[id],[role="button"][id],iframe,frame')];
    const isFrame = el => /^i?frame$/i.test(el.tagName);
    const elements = found.filter(el => !isFrame(el));
    // Say that visible frames were skipped, never read them. Give an address
    // only on the page's own site and without a query, which may hold a token.
    // Hidden and one-pixel frames are mostly trackers.
    const shown = found.filter(isFrame).filter(el => {
      const {width, height} = el.getBoundingClientRect();
      return width > 1 && height > 1 && getComputedStyle(el).visibility === 'visible';
    });
    const frames = shown.length;
    const frameURLs = shown.map(el => el.src).filter(src => typeof src === 'string' && src.length <= 300 &&
      src.startsWith(location.origin + '/') && !/[?#]/.test(src)).slice(0,3);
    // The note comes before text so that output truncation cannot drop it.
    const head = {title: document.title.slice(0,120),
      ...(frames && {unread_frames: `${frames} embedded frame(s) on this page were not read; their content is missing from text and controls.`}),
      ...(frameURLs.length && {frame_urls: frameURLs})};
    if (find) {
      const hits = links().filter(([text]) => text.toLowerCase().includes(squeeze(find).toLowerCase()));
      const note = !hits.length ? 'No link text contains that. find searches link texts only: call ego_read with find empty for the page text, controls and embedded pages.' :
        hits.length > 10 ? `Showing 10 of ${hits.length} links. Use a longer part of the text.` : '';
      return {...head, ...(note && {links_note: note}),
        links: hits.slice(0,10).map(([text, href]) => [text.slice(0,72), href])};
    }
    const linked = links().length;
    // Buttons without an ID follow the controls with one, and only when their
    // name is not empty, not too long and not shared with another button.
    const names = buttons().map(name);
    const unnamed = buttons().filter(el => !el.id && name(el).length > 7 && name(el).length <= 79 &&
      names.filter(n => n === name(el)).length === 1);
    return {...head,
      ...(linked && {links_note: `${linked} links not listed. For an address, call ego_read with find=<part of the link text>.`}),
      text: (document.body?.innerText ?? '').slice(0,1600),
      controls: elements.filter(el => el.type !== 'password' && el.getClientRects().length).map(el =>
        [el.id.slice(0,128), el.tagName, label(el).slice(0,72),
          el.tagName === 'INPUT' || el.tagName === 'BUTTON' ? String(el.type).slice(0,16) : ''])
        .concat(unnamed.map(el => [name(el), el.tagName, name(el).slice(7), 'button'])).slice(0,12)};
  }
  if (op === 'scroll') {
    window.scrollBy(0, direction === 'up' ? -600 : 600);
    return 'ok';
  }
  const matches = id.startsWith('button=') ? buttons().filter(el => name(el) === id) :
    [...document.querySelectorAll('[id]')].filter(el => el.id === id);
  if (matches.length !== 1) return 'denied';
  const el = matches[0];
  if (!el.isConnected || el.ownerDocument !== document || !el.getClientRects().length || el.matches(':disabled')) return 'denied';
  if (op === 'click') {
    if (!(el instanceof HTMLButtonElement || el instanceof HTMLInputElement) || el.type !== 'button') return 'denied';
    el.click();
    if (observeClick) {
      if (this !== document || window !== window.top) return 'outcome_unknown';
      return {status:'ok', url:location.href};
    }
  } else {
    if (op !== 'fill' || !(el instanceof HTMLTextAreaElement ||
      (el instanceof HTMLInputElement && ['text','search'].includes(el.type))) || el.readOnly) return 'denied';
    // A single-line input drops line breaks, so the value check could never confirm the write.
    if (el instanceof HTMLInputElement && /[\r\n]/.test(text)) return 'denied';
    // Bypass instance accessors so controlled fields can detect the input.
    const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(proto, 'value').set.call(el, text);
    el.dispatchEvent(new Event('input', {bubbles:true, composed:true}));
    if (el.value !== text) return 'outcome_unknown';
  }
  return 'ok';
}

function chunks(data) {
  const values = {};
  let chunk = '';
  for (const char of data) {
    if (Buffer.byteLength(chunk + char, 'utf8') > 240) {
      values[`part_${String(Object.keys(values).length).padStart(2,'0')}`] = chunk;
      chunk = '';
      if (Object.keys(values).length === 31) return {...values, truncated:'true'};
    }
    chunk += char;
  }
  values[`part_${String(Object.keys(values).length).padStart(2,'0')}`] = chunk;
  return values;
}

const sameOrigin = (a, b) => webURL(a) && new URL(a).origin === new URL(b).origin;

function callDocument(page, doc, {op, id, text, direction, url, observeClick, find}) {
  return page.cdp('Runtime.callFunctionOn', {objectId:doc.objectId,
    functionDeclaration:operate.toString(), returnByValue:true,
    arguments:[{value:{op,id,text,direction,url,observeClick,find}}]});
}

function validBatch(actions) {
  return Array.isArray(actions) && actions.length >= 1 && actions.length <= 12 && actions.every(a => {
    if (!a || Object.getPrototypeOf(a) !== Object.prototype) return false;
    const keys = Object.keys(a).length;
    if (a.action === 'read') return keys === 1;
    if (a.action === 'click') return keys === 2 && clickable(a.element);
    return a.action === 'fill' && identifier(a.element) && keys === 3 && typeof a.text === 'string' && Buffer.byteLength(a.text) <= 2048;
  });
}

async function claimBatchWrite() {
  await rename(new URL('write.ready', import.meta.url), new URL('write.claimed', import.meta.url));
}

async function runBatch(p, noStop, page, doc, url, currentTab, isCurrent, claimWrite, mark, busyMs) {
  let claimed = false;
  const reads = [];
  let completed = 0;
  const receipt = (status, step_state, stop_reason, reason) =>
    ok(chunks(JSON.stringify({status, completed, step_state, stop_reason, reason, reads})));
  for (const {action:op, element:id, text} of p.actions) {
    let sent = false;
    // A reason is only attached to a denial; an unconfirmed write carries none.
    const failure = reason => sent && writes.has(op) ? receipt('outcome_unknown', 'unknown') :
      receipt('denied', sent ? 'denied' : 'not_started', undefined, reason);
    try {
      mark('check_tab');
      if (!await isCurrent() || !await doc.same(budget(busyMs))) return failure('page_changed');
      await noStop(p.stopPath);
      if (writes.has(op) && !claimed) {
        try { await claimWrite(); } catch { return unknown; }
        claimed = true;
        await noStop(p.stopPath);
      }
      sent = true;
      mark('action');
      const reply = await callDocument(page, doc, {op,id,text,url,observeClick:op === 'click'});
      const value = reply?.result?.value;
      if (reply?.exceptionDetails) return failure();
      if (value === 'denied') return receipt('denied', 'denied', undefined, 'element_unavailable');
      if (op === 'click') {
        if (value?.status !== 'ok' || typeof value.url !== 'string') return failure();
        mark('verify');
        const tab = await currentTab();
        if (!tab) return failure();
        // The page acknowledged the click, then loaded a new document, as a
        // search form does. The click is done; the rest must not run there.
        const seen = await doc.afterClick();
        if (seen.replaced) {
          if (!sameOrigin(seen.url, url) || !sameOrigin(tab.url, url)) return failure();
          completed++;
          return completed === p.actions.length ? receipt('ok', undefined, 'route_changed') :
            receipt('denied', 'not_started', 'route_changed');
        }
        if (seen.url !== value.url) return failure();
        if (value.url !== url) {
          // The Ego registry may still report the old URL. Never reuse the
          // remaining actions after the bound document reports a new route.
          if (!sameOrigin(value.url, url) ||
              (tab.url !== url && tab.url !== value.url)) return failure();
          completed++;
          return completed === p.actions.length ? receipt('ok', undefined, 'route_changed') :
            receipt('denied', 'not_started', 'route_changed');
        }
        if (tab.url !== url) return failure();
        completed++;
        continue;
      }
      mark('verify');
      if (!await isCurrent() || !await doc.same()) return failure('page_changed');
      if (op === 'read') {
        if (value === null || typeof value !== 'object' || Array.isArray(value)) return failure();
        const observation = {step:completed+1,data:value};
        reads.push(observation);
        // Bound the whole receipt before chunking. Keep the step index when
        // dropping an observation; never return cut-off JSON.
        if (Buffer.byteLength(JSON.stringify(reads)) > 4600) observation.data = null;
      } else if (value !== 'ok') return failure();
      completed++;
    } catch (err) {
      // pinnedDocument's checks throw Error('document') when the bound document was replaced.
      return failure(err instanceof Stopped ? 'stopped' : err instanceof PageBusy ? 'page_busy' :
        err instanceof SpaceFailure ? err.message : err?.message === 'document' ? 'page_changed' : undefined);
    }
  }
  return receipt('ok');
}

// mark names the stage about to start; the caller decides where it is recorded.
export async function runSpace(p, checkStop, claimWrite = claimBatchWrite, mark = () => {}, busyMs = pageBusyMs) {
  const noStop = async path => { try { await checkStop(path); } catch { throw new Stopped(); } };
  if (p.op === 'batch' && !validBatch(p.actions)) return denied;
  if (!/^[a-f0-9]{32}$/.test(p.nonce) || typeof p.stopPath !== 'string') return denied;
  const title = 'RobotGo dedicated ' + p.nonce;
  const inspect = p.op === 'verify' || p.op === 'tabs' || p.op === 'recover';
  const fail = reason => inspect ? ok({space_failure:reason}) : denied;
  mark('check_stop');
  try { await noStop(p.stopPath); } catch { return inspect ? fail('guard') : p.op === 'create' ? denied : refuse('stopped'); }
  if (p.op === 'create') {
    try {
      // Even a same-named Space is never adopted on creation.
      mark('find_space');
      const spaces = await spaceRegistry();
      if (spaces.some(s => ['name','title','label'].some(k => s[k] === title))) return denied;
      const existingIDs = new Set(spaces.map(s => s.id));
      // The replaced Space must be gone. After Ego restarts, its ID may belong
      // to another Space; that counts as gone only when the replaced Space's
      // random name is nowhere in the registry.
      const goneID = p.retiredSpaceId ?? p.excludedSpaceId;
      const goneNonce = p.retiredSpaceId != null ? p.retiredNonce : p.excludedNonce;
      if (existingIDs.has(goneID) && !(/^[a-f0-9]{32}$/.test(goneNonce) &&
          occupied(spaces, goneID, 'RobotGo dedicated ' + goneNonce))) return denied;
      await noStop(p.stopPath);
      mark('create_space');
      const created = await taskSpace(title);
      // An ID absent before creation may be the retired or original one: Ego
      // renumbers after it restarts. The title and ownership are checked next.
      if (!Number.isSafeInteger(created.spaceId) || created.spaceId < 1 || existingIDs.has(created.spaceId)) return unknown;
      mark('verify');
      await requireSpace(created.spaceId, title);
      return ok({space_id:String(created.spaceId)});
    } catch { return unknown; }
  }
  if (p.op === 'recover') {
    if (p.spaceId !== 0) return denied;
    try {
      mark('find_space');
      const hits = (await spaceRegistry()).filter(s => ['name','title','label'].some(k => s[k] === title));
      if (hits.length === 0) return fail('recovery_unconfirmed');
      const {id} = hits[0];
      if (hits.length !== 1 || hits[0].ownership !== 'agent' || id < 1)
        return fail('identity_mismatch');
      const task = await findSpace(id, title);
      if (task === null) return fail('recovery_unconfirmed');
      try {
        mark('list_tabs');
        if (!Array.isArray(await task.tabs())) return fail('tabs_unavailable');
      } catch { return fail('tabs_unavailable'); }
      return ok({space_id:String(id)});
    } catch (err) { return err instanceof SpaceFailure ? fail(err.message) : denied; }
  }
  if (!Number.isSafeInteger(p.spaceId) || p.spaceId < 1) return denied;
  let actionStarted = false;
  try {
    mark('find_space');
    const task = await findSpace(p.spaceId, title);
    if (task === null) return inspect ? ok({space_absent:'true'}) : refuse('space_absent');
    if (p.op === 'verify') return ok();
    if (p.op === 'tabs') {
      try {
        mark('list_tabs');
        const tabs = await task.tabs();
        return ok(chunks(tabs.slice(0,16).map(t =>
          JSON.stringify({tab:String(t.label ?? '').slice(0,128),url:tabDisplayURL(t.url)})).join('\n')));
      } catch { return fail('tabs_unavailable'); }
    }
    mark('list_tabs');
    const tabs = await task.tabs();
    if (p.op === 'new_tab') {
      if (typeof task.newPage !== 'function') return denied;
      const labels = new Set(tabs.map(t => t.label)), targets = new Set(tabs.map(t => t.targetId));
      await noStop(p.stopPath);
      actionStarted = true;
      mark('action');
      const {label, targetId, spaceId} = await task.newPage();
      if (spaceId !== p.spaceId || !tabLabel(label) || !targetId || labels.has(label) || targets.has(targetId)) return unknown;
      mark('verify');
      const fresh = managedTab(await (await requireSpace(p.spaceId,title)).tabs(), label, p.spaceId);
      return fresh?.targetId === targetId ? ok({tab:label}) : unknown;
    }
    if (p.op === 'open' && p.tab !== 'p1') return denied;
    const tab = managedTab(tabs, p.tab, p.spaceId);
    if (!tab) return refuse('tab_unavailable');
    const {page, targetId} = tab;
    const currentTab = async () => {
      const current = managedTab(await (await requireSpace(p.spaceId,title)).tabs(), p.tab, p.spaceId);
      return current?.targetId === targetId ? current : null;
    };
    const isCurrent = async () => (await currentTab())?.url === tab.url;
    if (p.op === 'open' || p.op === 'navigate') {
      // Ego starts this Space with p1. Open may use that default tab, but
      // must never replace its web page or try to allocate a new label.
      if (p.op === 'open' && tab.url !== 'chrome://newtab/') return refuse('tab_occupied');
      if (!webURL(p.url)) return denied;
      mark('check_tab');
      if (!await isCurrent()) return refuse('page_changed');
      let before = null;
      try { before = await topFrame(page, budget(Math.min(busyMs, 1000))); } catch {}
      await noStop(p.stopPath);
      actionStarted = true;
      mark('action');
      let threw = false;
      try { await page.goto(p.url, {timeout:40000}); } catch { threw = true; }
      mark('verify');
      // goto may throw just before the error page is in place, so wait for it.
      const failed = await navigationFailed(page, before, p.url, budget(busyMs), threw);
      const after = await currentTab();
      if (failed && after) return refuse('page_load_failed');
      if (threw) return unknown;
      return after && webURL(after.url) ? ok() : unknown;
    }
    if (!webURL(tab.url)) return refuse('tab_not_web');
    if (p.op === 'screenshot') {
      let shown = null;
      try { shown = await topFrame(page, budget(busyMs)); } catch {}
      if (unreachable(shown)) return refuse('page_load_failed');
      mark('action');
      const shot = await page.cdp('Page.captureScreenshot', {format:'jpeg',quality:65,captureBeyondViewport:false});
      mark('verify');
      if (!await isCurrent()) return refuse('page_changed');
      if (typeof shot?.data !== 'string' || shot.data.length > 2800000 || !/^[A-Za-z0-9+/]+={0,2}$/.test(shot.data)) return denied;
      await writeFile(new URL('screenshot.jpg', import.meta.url), Buffer.from(shot.data,'base64'), {flag:'wx'});
      return ok();
    }
    if (!['read','click','fill','scroll','batch'].includes(p.op)) return denied;
    if (p.op === 'click' && !clickable(p.element) || p.op === 'fill' && !identifier(p.element)) return denied;
    let doc;
    mark('pin_document');
    try { doc = await pinnedDocument(page, tab.url, budget(busyMs)); }
    catch (err) {
      if (err instanceof LoadFailed) return refuse('page_load_failed');
      return err instanceof PageBusy ? refuse('page_busy') : err?.message === 'document' ? refuse('page_changed') : denied;
    }
    if (p.op === 'batch') return await runBatch(p, noStop, page, doc, tab.url, currentTab, isCurrent, claimWrite, mark, busyMs);
    mark('check_tab');
    if (!await doc.same(budget(busyMs)) || !await isCurrent()) return refuse('page_changed');
    await noStop(p.stopPath);
    actionStarted = writes.has(p.op);
    mark('action');
    const reply = await callDocument(page, doc, {op:p.op,id:p.element,text:p.text,direction:p.direction,url:tab.url,find:p.op === 'read' ? p.find : undefined});
    if (reply?.exceptionDetails) return actionStarted ? unknown : denied;
    const value = reply?.result?.value;
    if (value === 'denied') return refuse('element_unavailable');
    mark('verify');
    if (p.op === 'click' && value === 'ok') {
      const after = await currentTab(), seen = after && await doc.afterClick();
      if (!seen) return unknown;
      return (seen.replaced ? sameOrigin(seen.url, tab.url) && sameOrigin(after.url, tab.url) :
        seen.url === tab.url && after.url === tab.url) ? ok() : unknown;
    }
    if (!await isCurrent() || !await doc.same()) return actionStarted ? unknown : refuse('page_changed');
    if (p.op === 'read' && value && typeof value === 'object') return ok(chunks(JSON.stringify(value)));
    return value === 'ok' ? ok() : actionStarted ? unknown : denied;
  } catch (err) {
    if (inspect && err instanceof SpaceFailure) return fail(err.message);
    // Only calls before the action boundary are budgeted, so nothing was sent.
    if (err instanceof PageBusy) return refuse('page_busy');
    if (actionStarted) return unknown;
    if (err instanceof Stopped) return inspect || p.op === 'create' ? denied : refuse('stopped');
    return err instanceof SpaceFailure ? refuse(err.message) : denied;
  }
}
