// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.
//
// ego-cases.mjs prints an ego_script source that runs one acceptance case
// from cases.mjs on the real Ego (design §7.2). The fixture is inlined as a
// data: URL, so the site is forced ('netease' for netease.html, else
// 'generic'). A data: URL carries no query, so the fixture reads its modes
// from the URL fragment (#open&chips=1...) instead of location.search.
//
//   node docs/ego-webmail/test/ego-cases.mjs <#id> [--run N] [--nonce X]
//   node docs/ego-webmail/test/ego-cases.mjs <#id> --run N --expect
//   node docs/ego-webmail/test/ego-cases.mjs --leftovers
//
// Run 0 creates the TaskSpace m3x8-fixture-<nonce> and opens the fixture in
// its page p1; later runs of a multi-run case reuse it (pass the same
// --nonce); the last run closes the Space. Each source prints the template's
// `M3X8_RESULT {json}` line, then `M3X8_FIXTURE {json}` with the fixture's
// window.__m3x8 counters. --expect prints the expected result and check value
// for that run. --leftovers prints a read-only script that counts m3x8-*
// entries in the Windows temp directory.
import { randomBytes } from 'node:crypto';
import { readFileSync } from 'node:fs';

import { cases } from './cases.mjs';

const read = rel => readFileSync(new URL(rel, import.meta.url), 'utf8');
const argv = process.argv.slice(2);
const opt = name => { const i = argv.indexOf(name); return i >= 0 ? argv[i + 1] : undefined; };

if (argv.includes('--leftovers')) {
  process.stdout.write(`import { readdir } from 'node:fs/promises';
import { tmpdir } from 'node:os';
const n = (await readdir(tmpdir())).filter(f => f.startsWith('m3x8-')).length;
console.log('M3X8_LEFTOVERS ' + JSON.stringify({ count: n }));
`);
  process.exit(0);
}

const c = cases.find(x => x.id === argv[0]);
if (!c) {
  console.error('usage: node ego-cases.mjs <#id> [--run N] [--nonce X] [--expect] | --leftovers');
  process.exit(1);
}
const runs = c.runs ?? [{ params: c.params, expect: c.expect }];
const run = Number(opt('--run') ?? 0);
if (!Number.isInteger(run) || run < 0 || run >= runs.length) {
  console.error(`run must be 0..${runs.length - 1}`);
  process.exit(1);
}
const last = run === runs.length - 1;

if (argv.includes('--expect')) {
  // The local leftovers check runs on Linux; on Windows it is --leftovers.
  let check = c.checkExpect ?? null;
  if (check && typeof check === 'object' && 'leftovers' in check) { check = { ...check }; delete check.leftovers; }
  console.log(JSON.stringify({ expect: runs[run].expect, check: last ? check : null }));
  process.exit(0);
}

const nonce = opt('--nonce') ?? randomBytes(3).toString('hex');
if (!/^[0-9a-z]{1,16}$/.test(nonce)) { console.error('bad nonce'); process.exit(1); }
const site = c.fixture === 'netease.html' ? 'netease' : 'generic';
// A data: URL has no query, so the fixture reads its modes from the fragment;
// the fixture's base64 is then the same for every case.
const html = read(`../fixtures/${c.fixture}`).replace('new URLSearchParams(location.search)',
  'new URLSearchParams(location.hash.slice(1))');
const url = 'data:text/html;charset=utf-8;base64,' + Buffer.from(html).toString('base64') + '#' + (c.query ?? '');
const params = { ...runs[run].params, site };

const tpl = read('../webmail.mjs');
const begin = '// === M3X8 PARAMS BEGIN ===\n', end = '// === M3X8 PARAMS END ===\n';
// Whole-line comments are dropped to keep the source short; code is unchanged.
const strip = s => s.split('\n').filter(l => !/^\s*\/\//.test(l)).join('\n');
const [head, rest] = [strip(tpl.slice(0, tpl.indexOf(begin))), strip(tpl.slice(tpl.indexOf(end) + end.length))];
const fields = Object.entries(params).map(([k, v]) => `  ${k}: ${JSON.stringify(v)},`).join('\n');

process.stdout.write(`${head}const m3x8Space = await taskSpace(${JSON.stringify(`m3x8-fixture-${nonce}`)});
const m3x8Page = m3x8Space.page('p1');
${run === 0 ? `await m3x8Page.goto(${JSON.stringify(url)}, { timeout: 30000 });\n` : ''}${begin}const PARAMS = {
  spaceId: m3x8Space.spaceId,
${fields}
};
${end}${rest}
const m3x8Fixture = await m3x8Page.evaluate(() => window.__m3x8 ?? null);
console.log('M3X8_FIXTURE ' + JSON.stringify(m3x8Fixture));
${last ? 'await m3x8Space.finish({ keep: [] });\n' : ''}`);
