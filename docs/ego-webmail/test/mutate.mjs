// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.

// mutate.mjs is the mutation self-check (design §8). It runs the whole suite
// once on the template as it is, which must be all green, then once per
// marked mutant on a copy under $HOME/m3x8-run-*/. A mutant is killed when at
// least one case fails; each must also fail the cases listed in MUTANTS.
// Exit code 0 when every mutant is killed as expected, 1 otherwise.
//
//   node docs/ego-webmail/test/mutate.mjs      (M3X8_JOBS=N mutants at a time, default 3)
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = dirname(fileURLToPath(import.meta.url));
const ROOT = join(HERE, '..', '..', '..');
const TEMPLATE = join(HERE, '..', 'webmail.mjs');
// Quoted glob, expanded by node itself (Node 24 treats a directory as a file).
const GLOB = 'docs/ego-webmail/test/*.test.mjs';

// The code between /*M:<name>*/ and /*/M*/ is replaced by `with`.
export const MUTANTS = [
  { name: 'upload-wait', with: 'return true;', expect: ['#4', '#6'] },
  { name: 'chip-count', with: '', expect: ['#5', '#8', '#17', '#18', '#30'] },
  { name: 'single-send', with: '', expect: ['#10'] },
  { name: 'poll-20s', with: 'const limit = 2;', expect: ['#8', '#18'] },
  { name: 'no-click-on-fail', with: '', expect: ['#9', '#10'] },
  { name: 'draft-scope-fallback', with: 'return null;', expect: ['#36'] },
  { name: 'draft-scope-search', with: 'const visibleScopes = () => all(document, selector).filter(shown);', expect: ['#36'] },
  { name: 'bars-inside', target: 'fixture', with: 'const barsInside = false;', expect: ['#24'] },
  { name: 'saved-163', with: '', expect: ['#40'] },
];

function mutate(src, m) {
  const re = new RegExp(`/\\*M:${m.name}\\*/[\\s\\S]*?/\\*/M\\*/`, 'g');
  const n = src.match(re)?.length ?? 0;
  if (n !== 1) throw new Error(`marker ${m.name} found ${n} times`);
  return src.replace(re, () => m.with);
}

// suite runs the selected cases against one template and reads the TAP summary.
function suite(template, caseIds, fixtures) {
  return new Promise((resolve, reject) => {
    const p = spawn(process.execPath, ['--test', '--test-reporter=tap', GLOB], {
      cwd: ROOT, env: { ...process.env, M3X8_TEMPLATE: template, M3X8_CASES: caseIds?.join(',') ?? '', M3X8_FIXTURES: fixtures ?? '' }, stdio: ['ignore', 'pipe', 'pipe'],
    });
    let out = '';
    p.stdout.on('data', d => { out += d; });
    p.stderr.on('data', d => { out += d; });
    p.on('error', reject);
    p.on('close', () => {
      const num = k => Number(out.match(new RegExp(`^# ${k} (\\d+)$`, 'm'))?.[1] ?? NaN);
      const failing = [...out.matchAll(/^not ok \d+ - \\?(#\S+)/gm)].map(x => x[1]);
      resolve({ tests: num('tests'), pass: num('pass'), fail: num('fail'), failing });
    });
  });
}

async function pool(items, jobs, fn) {
  const out = [];
  let next = 0;
  await Promise.all(Array.from({ length: Math.min(jobs, items.length) }, async () => {
    while (next < items.length) { const k = next++; out[k] = await fn(items[k]); }
  }));
  return out;
}

async function main() {
  const src = readFileSync(TEMPLATE, 'utf8');
  const fixture = readFileSync(join(HERE, '..', 'fixtures', 'netease.html'), 'utf8');
  const copies = MUTANTS.map(m => [m, mutate(m.target === 'fixture' ? fixture : src, m)]);
  const dir = mkdtempSync(join(homedir(), 'm3x8-run-'));
  try {
    const base = join(dir, 'baseline.mjs');
    writeFileSync(base, src);
    const b = await suite(base);
    if (!(b.tests > 0 && b.fail === 0 && b.pass === b.tests)) {
      console.log(`baseline: FAILED pass ${b.pass}/${b.tests} (failing: ${b.failing.join(',')})`);
      return 1;
    }
    console.log(`baseline: pass ${b.pass}/${b.tests}`);
    const jobs = Math.max(1, Number(process.env.M3X8_JOBS) || 3);
    const results = await pool(copies, jobs, async ([m, text]) => {
      let template = base;
      let fixtures = '';
      if (m.target === 'fixture') {
        fixtures = join(dir, `${m.name}-fixtures`);
        mkdirSync(fixtures);
        writeFileSync(join(fixtures, 'netease.html'), text);
      } else {
        template = join(dir, `${m.name}.mjs`);
        writeFileSync(template, text);
      }
      return [m, await suite(template, m.expect, fixtures)];
    });
    let code = 0;
    for (const [m, r] of results) {
      if (!r.failing.length) {
        console.log(`mutant ${m.name}: SURVIVED`);
        code = 1;
        continue;
      }
      console.log(`mutant ${m.name}: killed (${r.failing.length} failing: ${r.failing.join(',')})`);
      const missed = m.expect.filter(id => !r.failing.includes(id));
      const unexpected = r.failing.filter(id => !m.expect.includes(id));
      if (missed.length) {
        console.log(`mutant ${m.name}: expected also failing: ${missed.join(',')}`);
        code = 1;
      }
      if (unexpected.length) {
        console.log(`mutant ${m.name}: unexpected failing cases: ${unexpected.join(',')}`);
        code = 1;
      }
    }
    return code;
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

process.exitCode = await main();
