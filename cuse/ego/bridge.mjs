// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.
import { appendFileSync } from 'node:fs';
import { lstat, open, rename, unlink } from 'node:fs/promises';
import { dirname, isAbsolute } from 'node:path';

// Stage marks name what is about to start and go to a file: a killed Ego CLI
// loses everything written to its output, but not lines already appended.
// Timing never changes a result, so a failed or surplus mark is dropped.
const stageLog = new URL('stages.log', import.meta.url);
let marked = 0;
function mark(name) {
  if (marked >= 48) return;
  marked++;
  try { appendFileSync(stageLog, name + ' ' + Date.now() + '\n'); } catch {}
}

const request = new URL('request.json', import.meta.url);
const inflight = new URL('inflight.json', import.meta.url);
const limit = 16 << 10;
const identifier = s => typeof s === 'string' && /^[a-zA-Z0-9_-]{1,128}$/.test(s);

async function load() {
  const f = await open(inflight, 'r');
  try {
    const bytes = Buffer.alloc(limit + 1);
    let size = 0;
    while (size < bytes.length) {
      const { bytesRead } = await f.read(bytes, size, bytes.length - size, size);
      if (bytesRead === 0) break;
      size += bytesRead;
    }
    if (size > limit) throw new Error('size');
    return JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(bytes.subarray(0, size)));
  } finally {
    await f.close();
  }
}

function validBinding(p) {
  if (!Number.isSafeInteger(p.spaceId) || p.spaceId <= 0 || !identifier(p.label) ||
      !identifier(p.targetId) || typeof p.url !== 'string') throw new Error('request');
  const url = new URL(p.url);
  const loopback = ['localhost', '[::1]'].includes(url.hostname) || /^127(?:\.\d{1,3}){3}$/.test(url.hostname);
  if (url.href !== p.url || url.username || url.password || p.url.includes('#') ||
      !(url.protocol === 'https:' || (url.protocol === 'http:' && loopback))) throw new Error('address');
}

async function requireOwner(p) {
  const spaces = (await listTaskSpaces()).filter(s => s.id === p.spaceId);
  if (spaces.length !== 1 || spaces[0].ownership !== 'agent') throw new Error('ownership');
}

async function boundPage(task, p) {
  const tabs = (await task.tabs()).filter(t => t.label === p.label);
  if (tabs.length !== 1 || tabs[0].targetId !== p.targetId || tabs[0].url !== p.url || !tabs[0].page) throw new Error('binding');
  return tabs[0].page;
}

async function inspect(p) {
  if (Object.keys(p).sort().join(',') !== 'controls,label,op,spaceId,targetId,url' ||
      !p.controls || Object.getPrototypeOf(p.controls) !== Object.prototype) throw new Error('request');
  const controls = Object.entries(p.controls);
  if (controls.length > 32 || controls.some(([name, control]) => !identifier(name) || !control ||
      Object.keys(control).sort().join(',') !== 'id,read' || !identifier(control.id) || typeof control.read !== 'boolean')) throw new Error('controls');
  mark('check_owner');
  await requireOwner(p);
  mark('find_space');
  const task = await taskSpace(p.spaceId);
  mark('check_tab');
  const page = await boundPage(task, p);
  mark('pin_document');
  const documentId = await identifyDocument(page, p.url);
  const objectId = await pinDocument(page);
  await requireDocument(page, { ...p, documentId });
  mark('action');
  const reply = await page.cdp('Runtime.callFunctionOn', {
    objectId, functionDeclaration: readDocument.toString(),
    arguments: [{ value: { url: p.url, controls: p.controls } }], returnByValue: true,
  });
  mark('verify');
  await requireOwner(p);
  await requireDocument(await boundPage(task, p), { ...p, documentId });
  const raw = reply?.result?.value;
  if (reply?.exceptionDetails || !raw?.matches || !raw?.values) throw new Error('readback');
  const matches = Object.create(null);
  const values = Object.create(null);
  for (const [name, control] of controls) {
    const count = raw.matches[name];
    if (!Object.hasOwn(raw.matches, name) || ![0, 1, 2].includes(count)) throw new Error('cardinality');
    matches[name] = count;
    if (!control.read) continue;
    const value = raw.values[name];
    if (count !== 1 || !Object.hasOwn(raw.values, name) || typeof value !== 'string' || Buffer.byteLength(value, 'utf8') > 256) throw new Error('readback');
    values[name] = value;
  }
  return { documentId, matches, values };
}

function readDocument({ url, controls }) {
  if (this !== document || window !== window.top || location.href !== url) throw new Error('binding');
  const matches = Object.create(null);
  const values = Object.create(null);
  for (const [name, control] of Object.entries(controls)) {
    const found = this.querySelectorAll(`[id="${control.id}"]`);
    matches[name] = Math.min(found.length, 2); // 2 means two or more.
    if (!control.read) continue;
    if (found.length !== 1) throw new Error('cardinality');
    const el = found[0];
    let value;
    if (el.tagName === 'TEXTAREA' || (el.tagName === 'INPUT' && ['text', 'search'].includes(el.type))) value = el.value;
    else if (el.tagName === 'OUTPUT') value = el.textContent;
    else throw new Error('element type');
    if (typeof value !== 'string' || value.length > 256) throw new Error('value');
    values[name] = value;
  }
  return { matches, values };
}

async function requireNoStop(path) {
  // Only a missing marker is safe. Distinguish a missing parent from a parent
  // that exists but cannot be traversed as a directory.
  let current = path;
  for (;;) {
    try {
      const entry = await lstat(current);
      if (current === path || !entry.isDirectory()) throw new Error('stop');
      return;
    } catch (err) {
      if (err?.code !== 'ENOENT') throw err;
    }
    const parent = dirname(current);
    if (parent === current) throw new Error('stop');
    current = parent;
  }
}

async function identifyDocument(page, url) {
  const { frame } = (await page.cdp('Page.getFrameTree')).frameTree ?? {};
  if (!identifier(frame?.id) || !identifier(frame?.loaderId) || frame.parentId || frame.url !== url) throw new Error('document');
  return JSON.stringify([frame.id, frame.loaderId]);
}

async function requireDocument(page, p) {
  if (await identifyDocument(page, p.url) !== p.documentId) throw new Error('document');
}

async function pinDocument(page) {
  const { root } = await page.cdp('DOM.getDocument', { depth: 0 });
  if (!Number.isSafeInteger(root?.backendNodeId) || root.backendNodeId <= 0 || root.nodeType !== 9) throw new Error('document');
  const { object } = await page.cdp('DOM.resolveNode', { backendNodeId: root.backendNodeId });
  if (typeof object?.objectId !== 'string' || !object.objectId) throw new Error('document');
  return object.objectId;
}

function applyToDocument({ op, id, text, url }) {
  if (this !== document || window !== window.top || location.href !== url) return 'denied';
  const matches = this.querySelectorAll(`[id="${id}"]`);
  if (matches.length !== 1) return 'denied';
  const el = matches[0];
  if (el.ownerDocument !== this || !el.isConnected || el.matches(':disabled')) return 'denied';
  if (op === 'click') {
    // Never click a submit control or link. Behavior of a local button must
    // still be reviewed by the operator; this is not a website sandbox.
    if (!(el instanceof HTMLButtonElement) || el.type !== 'button' || el.disabled) return 'denied';
    el.click();
  } else {
    if (op !== 'fill' || !(el instanceof HTMLTextAreaElement ||
        (el instanceof HTMLInputElement && ['text', 'search'].includes(el.type))) ||
        el.readOnly || el.disabled) return 'denied';
    el.value = text;
    el.dispatchEvent(new Event('input', { bubbles: true, composed: true }));
    if (el.value !== text) return 'outcome_unknown';
  }
  return el.ownerDocument === this && el.isConnected && this === document && location.href === url
    ? 'ok' : 'outcome_unknown';
}

async function write(p) {
  if (Object.keys(p).sort().join(',') !== 'control,documentId,label,op,spaceId,stopPath,targetId,text,url' ||
      !p.control || Object.keys(p.control).sort().join(',') !== 'id,operations' || !identifier(p.control.id) ||
      !Array.isArray(p.control.operations) || !p.control.operations.includes(p.op) ||
      p.control.operations.some(op => !['read', 'click', 'fill'].includes(op)) ||
      typeof p.documentId !== 'string' || !p.documentId ||
      typeof p.stopPath !== 'string' || !isAbsolute(p.stopPath) ||
      typeof p.text !== 'string' || Buffer.byteLength(p.text, 'utf8') > 256 || (p.op === 'click' && p.text !== '')) {
    throw new Error('request');
  }
  mark('check_stop');
  await requireNoStop(p.stopPath);
  mark('check_owner');
  await requireOwner(p);
  mark('find_space');
  const task = await taskSpace(p.spaceId);
  mark('check_tab');
  const page = await boundPage(task, p);
  mark('pin_document');
  await requireDocument(page, p);
  const objectId = await pinDocument(page);
  await requireOwner(p);
  const current = await boundPage(task, p);
  await requireDocument(current, p);
  await requireNoStop(p.stopPath);

  // Beyond this boundary an exception is not proof of non-execution.
  mark('action');
  try {
    const reply = await current.cdp('Runtime.callFunctionOn', {
      objectId,
      functionDeclaration: applyToDocument.toString(),
      arguments: [{ value: { op: p.op, id: p.control.id, text: p.text, url: p.url } }],
      returnByValue: true,
    });
    if (!reply?.exceptionDetails && reply?.result?.value === 'denied') return 'denied';
    if (!reply?.exceptionDetails && reply?.result?.value === 'ok') {
      mark('verify');
      await requireOwner(p);
      await requireDocument(await boundPage(task, p), p);
      return 'ok';
    }
  } catch {
    // Do not expose raw browser errors or retry a possibly executed action.
  }
  return 'outcome_unknown';
}

let claimed = false;
let result = { status: 'denied' };
let dedicated = false;
try {
  // One freshly created directory per invocation; there is never a restage.
  mark('claim');
  await rename(request, inflight);
  claimed = true;
  const p = await load();
  if (!p || Object.getPrototypeOf(p) !== Object.prototype) throw new Error('request');
  if (p.mode === 'dedicated') {
    dedicated = true;
    const {runSpace} = await import('./space.mjs');
    result = await runSpace(p, requireNoStop, undefined, mark);
  } else {
    validBinding(p);
    if (p.op === 'read') result = { status: 'ok', ...await inspect(p) };
    else if (p.op === 'click' || p.op === 'fill') result = { status: await write(p) };
  }
} catch {
  // Do not return request contents or raw browser diagnostics.
} finally {
  if (claimed) await unlink(inflight);
}
mark('report');
console.log('EGO_BRIDGE_RECORD=' + JSON.stringify(result));
// A discarded page call can keep Ego's connection open; leave once the record is out.
if (dedicated) process.stdout.write('', () => process.exit(0));
