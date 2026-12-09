// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.

// Offline harness for the webmail template: a headless Chromium reached over
// CDP, a local server for the fixtures, and stand-ins for the four Ego calls
// the template uses (listTaskSpaces, taskSpace, task.tabs, page.cdp).
//
// The snap Chromium cannot see hidden directories under $HOME or its own
// private /tmp, and this sandbox cannot signal it, so every directory the
// browser touches lives under $HOME/m3x8-run-* and the browser is shut down
// with CDP Browser.close.
import { spawn } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { homedir } from 'node:os';
import { extname, join, resolve, sep } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

export const FIXTURES = fileURLToPath(new URL('../fixtures/', import.meta.url));
export const fixturesPath = () => process.env.M3X8_FIXTURES || FIXTURES;
// M3X8_TEMPLATE lets mutate.mjs point the suite at a mutated copy.
export const templatePath = () => process.env.M3X8_TEMPLATE || fileURLToPath(new URL('../webmail.mjs', import.meta.url));
const PARAMS_BLOCK = /\/\/ === M3X8 PARAMS BEGIN ===\n[\s\S]*?\/\/ === M3X8 PARAMS END ===\n/;
export const HOSTS = ['mail.163.com', 'mail.example.test'];
const TYPES = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css' };

const sleep = ms => new Promise(r => setTimeout(r, ms));

// within settles with p, or after ms with fallback() (which may throw), and
// clears its timer either way so no timer keeps the test process alive.
async function within(p, ms, fallback = () => undefined) {
  let timer;
  const late = new Promise((ok, fail) => {
    timer = setTimeout(() => { try { ok(fallback()); } catch (e) { fail(e); } }, ms);
  });
  try { return await Promise.race([p, late]); } finally { clearTimeout(timer); }
}

// runDir makes a non-hidden directory under $HOME that the snap browser can read.
export function runDir() {
  const dir = mkdtempSync(join(homedir(), 'm3x8-run-'));
  mkdirSync(join(dir, 'tmp'));
  return dir;
}

// serveFixtures serves FIXTURES under /fixtures/ on a random loopback port.
export function serveFixtures() {
  const root = resolve(fixturesPath());
  const server = createServer((req, res) => {
    const path = decodeURIComponent(new URL(req.url, 'http://x').pathname);
    const file = resolve(root, '.' + path.replace(/^\/fixtures\//, '/'));
    if (!path.startsWith('/fixtures/') || !file.startsWith(root + sep) || !existsSync(file)) {
      res.writeHead(404).end();
      return;
    }
    res.writeHead(200, { 'content-type': TYPES[extname(file)] ?? 'application/octet-stream' });
    res.end(readFileSync(file));
  });
  return new Promise((ok, fail) => {
    server.once('error', fail);
    server.listen(0, '127.0.0.1', () => ok({
      port: server.address().port,
      close: () => new Promise(r => server.close(r)),
    }));
  });
}

function cdpClient(ws) {
  let next = 0;
  const pending = new Map();
  const listeners = new Set();
  ws.onmessage = ({ data }) => {
    const msg = JSON.parse(data);
    if (msg.id !== undefined && pending.has(msg.id)) {
      const { ok, fail, method } = pending.get(msg.id);
      pending.delete(msg.id);
      if (msg.error) fail(new Error(`${method}: ${msg.error.message}`));
      else ok(msg.result);
      return;
    }
    for (const fn of listeners) fn(msg);
  };
  ws.onclose = () => {
    for (const { fail, method } of pending.values()) fail(new Error(`${method}: socket closed`));
    pending.clear();
  };
  return {
    send(method, params = {}, sessionId) {
      const id = ++next;
      return new Promise((ok, fail) => {
        pending.set(id, { ok, fail, method });
        ws.send(JSON.stringify(sessionId ? { id, method, params, sessionId } : { id, method, params }));
      });
    },
    on(fn) { listeners.add(fn); return () => listeners.delete(fn); },
  };
}

// startBrowser launches Chromium with the fixture hosts mapped to the local server.
export async function startBrowser() {
  if (typeof WebSocket !== 'function') throw new Error('node WebSocket missing; need Node 22+');
  const dir = runDir();
  const server = await serveFixtures();
  const bin = process.env.M3X8_CHROMIUM || '/snap/bin/chromium';
  const rules = HOSTS.map(h => `MAP ${h} 127.0.0.1:${server.port}`).join(', ');
  const proc = spawn(bin, [
    '--headless=new', '--no-first-run', '--no-default-browser-check',
    '--remote-debugging-port=0', `--user-data-dir=${join(dir, 'ud')}`,
    `--host-resolver-rules=${rules}`, 'about:blank',
  ], { stdio: ['ignore', 'ignore', 'pipe'] });
  let exited = false;
  let log = '';
  const gone = new Promise(r => proc.once('exit', () => { exited = true; r(); }));
  proc.once('error', () => { exited = true; });
  proc.stderr.on('data', b => { log = (log + b).slice(-4096); });

  // The template writes attachments under os.tmpdir(); the snap browser can
  // only read them there if TMPDIR points into the run directory.
  const savedTmp = process.env.TMPDIR;
  process.env.TMPDIR = join(dir, 'tmp');
  const cleanup = async () => {
    await server.close();
    rmSync(dir, { recursive: true, force: true });
    if (savedTmp === undefined) delete process.env.TMPDIR;
    else process.env.TMPDIR = savedTmp;
  };
  const portFile = join(dir, 'ud', 'DevToolsActivePort');
  for (let i = 0; i < 200 && !exited && !existsSync(portFile); i++) await sleep(100);
  const lines = existsSync(portFile) ? readFileSync(portFile, 'utf8').split('\n') : [];
  if (!lines[0] || !lines[1]) {
    try { proc.kill(); } catch {}
    await cleanup();
    throw new Error(`chromium did not start (${bin}); stderr tail:\n${log}`);
  }
  const ws = new WebSocket(`ws://127.0.0.1:${lines[0]}${lines[1].trim()}`);
  await new Promise((ok, fail) => { ws.onopen = ok; ws.onerror = () => fail(new Error('CDP connect failed')); });
  const cdp = cdpClient(ws);

  return {
    dir,
    port: server.port,
    cdp,
    pid: proc.pid,
    // openPage creates a tab, waits for its load event, and returns an Ego-shaped tab.
    async openPage(url, label = 'm3x8') {
      const { targetId } = await cdp.send('Target.createTarget', { url: 'about:blank' });
      const { sessionId } = await cdp.send('Target.attachToTarget', { targetId, flatten: true });
      const page = { cdp: (method, params) => cdp.send(method, params, sessionId) };
      await page.cdp('Page.enable');
      const loaded = new Promise(ok => {
        const off = cdp.on(m => {
          if (m.sessionId === sessionId && m.method === 'Page.loadEventFired') { off(); ok(); }
        });
      });
      await page.cdp('Page.navigate', { url });
      await within(loaded, 15000, () => { throw new Error(`load timeout: ${url}`); });
      return { label, targetId, url, page };
    },
    closePage(tab) { return cdp.send('Target.closeTarget', { targetId: tab.targetId }); },
    // close shuts Chromium down over CDP and removes the run directory.
    async close() {
      try { await within(cdp.send('Browser.close'), 2000); } catch {}
      await within(gone, 5000);
      try { ws.close(); } catch {}
      await cleanup();
      if (!exited) throw new Error(`chromium did not exit: pid ${proc.pid}`);
      return { exited };
    },
  };
}

// fakeEgo installs the Ego globals the template calls. Every page.cdp call is
// counted so a test can assert that a refusal touched the page zero times.
// tamper(method, params, result) may rewrite a reply, to test the template's
// output whitelist against a page function that returns something it should not.
export function fakeEgo({ spaceId = 7, ownership = 'agent', tabs = [], tamper } = {}) {
  const calls = [];
  const wrapped = tabs.map(t => ({
    ...t,
    page: {
      cdp: async (method, params) => {
        calls.push(method);
        const result = await t.page.cdp(method, params);
        return tamper ? tamper(method, params, result) : result;
      },
    },
  }));
  const saved = { listTaskSpaces: globalThis.listTaskSpaces, taskSpace: globalThis.taskSpace };
  globalThis.listTaskSpaces = async () => [{ id: spaceId, ownership, title: 'm3x8-test' }];
  globalThis.taskSpace = async id => {
    if (id !== spaceId) throw new Error(`no task space ${id}`);
    return { tabs: async () => wrapped };
  };
  return {
    calls,
    restore() { Object.assign(globalThis, saved); },
  };
}

let runs = 0;
// runTemplate puts params into the template's PARAMS block, runs the result as
// a module, and returns every console.log line plus the parsed M3X8_RESULT.
export async function runTemplate(params, dir) {
  const src = readFileSync(templatePath(), 'utf8');
  if (!PARAMS_BLOCK.test(src)) throw new Error('template has no PARAMS block');
  const block = `// === M3X8 PARAMS BEGIN ===\nconst PARAMS = ${JSON.stringify(params)};\n// === M3X8 PARAMS END ===\n`;
  return runSource(src.replace(PARAMS_BLOCK, () => block), dir);
}

// runSource runs a complete script (e.g. one written by pack.mjs) as is.
export async function runSource(src, dir) {
  const file = join(dir, `run-${process.pid}-${++runs}.mjs`);
  writeFileSync(file, src);
  const lines = [];
  const log = console.log;
  console.log = (...args) => { lines.push(args.join(' ')); };
  try {
    await import(pathToFileURL(file).href);
  } finally {
    console.log = log;
  }
  const hits = lines.filter(l => l.startsWith('M3X8_RESULT '));
  return { lines, hits, result: hits.length === 1 ? JSON.parse(hits[0].slice('M3X8_RESULT '.length)) : undefined };
}
