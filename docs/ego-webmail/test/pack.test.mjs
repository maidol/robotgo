// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdirSync, readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { after, test } from 'node:test';

import { fakeEgo, runSource, startBrowser } from './harness.mjs';

const PACK = fileURLToPath(new URL('../pack.mjs', import.meta.url));
// The browser starts on first use: a before() hook would also start it when
// --test-name-pattern filters every test here out, and nothing would close it.
let browser;
let work = 0;
const selectedCases = process.env.M3X8_CASES ? new Set(process.env.M3X8_CASES.split(',')) : null;
const ensureBrowser = async () => (browser ??= await startBrowser());
after(async () => { await browser?.close(); });

// bytes returns n bytes that gzip cannot shrink, the same on every run.
function bytes(seed, n) {
  const out = [];
  for (let h = seed; out.length * 32 < n;) { h = createHash('sha256').update(h).digest('hex'); out.push(Buffer.from(h, 'hex')); }
  return Buffer.concat(out).subarray(0, n);
}

async function setup(files) {
  const dir = join((await ensureBrowser()).dir, `pack-${++work}`);
  mkdirSync(dir);
  writeFileSync(join(dir, 's.txt'), 'Weekly notes\n');
  writeFileSync(join(dir, 'b.txt'), 'Line one\nLine two\n');
  for (const [name, data] of Object.entries(files)) writeFileSync(join(dir, name), data);
  return dir;
}

function pack(dir, out, files, extra = []) {
  const r = spawnSync(process.execPath, [PACK, '--action', 'compose', '--space', '18', '--subject-file', join(dir, 's.txt'),
    '--body-file', join(dir, 'b.txt'), '--out', join(dir, out), ...extra, ...files.map(f => join(dir, f))], { encoding: 'utf8' });
  return { code: r.status, lines: r.stdout.split('\n').filter(Boolean), stderr: r.stderr };
}

const paramsOf = text => new Function(
  `${text.match(/\/\/ === M3X8 PARAMS BEGIN ===\n([\s\S]*?)\/\/ === M3X8 PARAMS END ===/)[1]} return PARAMS;`)();

test('#25 pack splits three files into two sources that each fit the budget', { skip: !!selectedCases && !selectedCases.has('#25') }, async () => {
  const dir = await setup({ 'a.bin': bytes('a', 3000), 'b.bin': bytes('b', 3000), 'c.bin': bytes('c', 3000) });
  // The budget is what two files need, so the third must go in a second source.
  const two = pack(dir, 'two', ['a.bin', 'b.bin']);
  assert.equal(two.code, 0, two.stderr);
  const budget = statSync(join(dir, 'two', 'compose-1.mjs')).size + 16;

  const r = pack(dir, 'out', ['a.bin', 'b.bin', 'c.bin'], ['--budget', String(budget)]);
  assert.equal(r.code, 0, r.stderr);
  assert.deepStrictEqual(readdirSync(join(dir, 'out')).sort(), ['compose-1.mjs', 'compose-2.mjs']);
  const size = f => statSync(join(dir, 'out', f)).size;
  assert.deepStrictEqual(r.lines, [
    `compose-1.mjs ${size('compose-1.mjs')} bytes: a.bin, b.bin`,
    `compose-2.mjs ${size('compose-2.mjs')} bytes: c.bin`,
  ]);
  const got = [];
  for (const f of ['compose-1.mjs', 'compose-2.mjs']) {
    assert.ok(size(f) <= budget, `${f} is ${size(f)} bytes, budget ${budget}`);
    const p = paramsOf(readFileSync(join(dir, 'out', f), 'utf8'));
    assert.deepStrictEqual({ ...p, attachments: undefined }, {
      action: 'compose', spaceId: 18, subject: 'Weekly notes', body: 'Line one\nLine two', attachments: undefined,
    });
    for (const x of p.attachments) {
      const data = readFileSync(join(dir, x.name));
      assert.equal(x.sha256, createHash('sha256').update(data).digest('hex'));
      got.push(x.name);
    }
  }
  assert.deepStrictEqual(got, ['a.bin', 'b.bin', 'c.bin']);
});

test('#25b a file that cannot fit in one source on its own stops pack with exit 2', { skip: !!selectedCases && !selectedCases.has('#25b') }, async () => {
  const dir = await setup({ 'a.bin': bytes('a', 3000), 'big.bin': bytes('big', 9000) });
  const one = pack(dir, 'one', ['a.bin']);
  assert.equal(one.code, 0, one.stderr);
  const budget = statSync(join(dir, 'one', 'compose-1.mjs')).size + 16;
  const r = pack(dir, 'out', ['a.bin', 'big.bin'], ['--budget', String(budget)]);
  assert.deepStrictEqual({ code: r.code, lines: r.lines }, { code: 2, lines: ['too large: big.bin'] });
});

test('#26 the first packed source runs as is and composes like #4', { skip: !!selectedCases && !selectedCases.has('#26') }, async () => {
  const dir = await setup({ 'a.md': '# a\n' });
  const r = pack(dir, 'out', ['a.md']);
  assert.equal(r.code, 0, r.stderr);
  const src = readFileSync(join(dir, 'out', 'compose-1.mjs'), 'utf8');
  assert.equal(src.split('"spaceId":18').length, 2);
  const tab = await browser.openPage(`http://mail.example.test:${browser.port}/fixtures/generic.html?upload=3s`);
  const ego = fakeEgo({ spaceId: 7, ownership: 'agent', tabs: [tab] });
  try {
    const run = await runSource(src.replace('"spaceId":18', '"spaceId":7'), browser.dir);
    assert.equal(run.hits.length, 1, run.lines.join('\n'));
    assert.deepStrictEqual(run.result, {
      ok: true, action: 'compose', opened: true, wrote: { subject: true, body: true },
      uploadedNow: ['a.md'], draftSaved: true,
      probe: {
        provider: 'generic', loggedIn: true, composeOpen: true, recipientCount: 0, subjectLength: 12, bodyLength: 17,
        attachments: [{ name: 'a.md', uploaded: true }],
      },
    });
  } finally {
    ego.restore();
    await browser.closePage(tab);
  }
});
