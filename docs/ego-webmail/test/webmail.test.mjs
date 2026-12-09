// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { after, before, test } from 'node:test';

import { cases } from './cases.mjs';
import { fakeEgo, runTemplate, startBrowser, templatePath } from './harness.mjs';

const SPACE = 7;
let browser;
before(async () => { browser = await startBrowser(); });
after(async () => { await browser?.close(); });

const selectedCases = process.env.M3X8_CASES ? new Set(process.env.M3X8_CASES.split(',')) : null;
for (const c of cases.filter(c => !selectedCases || selectedCases.has(c.id))) {
  test(`${c.id} ${c.title}`, async () => {
    const host = c.host ?? 'mail.example.test';
    const url = `http://${host}:${browser.port}/fixtures/${c.fixture}${c.query ? '?' + c.query : ''}`;
    const tab = await browser.openPage(url);
    const ego = fakeEgo({ spaceId: SPACE, ownership: c.ownership ?? 'agent', tabs: [tab], tamper: c.tamper });
    // fixture() reads window.__m3x8; leftovers() lists template temp dirs.
    const ctx = {
      calls: ego.calls,
      fixture: async () => (await tab.page.cdp('Runtime.evaluate', { expression: 'window.__m3x8', returnByValue: true })).result.value,
      leftovers: () => readdirSync(join(browser.dir, 'tmp')).filter(n => n.startsWith('m3x8-')),
    };
    try {
      for (const [i, r] of (c.runs ?? [{ params: c.params, expect: c.expect }]).entries()) {
        const run = await runTemplate({ spaceId: SPACE, ...r.params }, browser.dir);
        assert.equal(run.hits.length, 1, `run ${i + 1}: want exactly one M3X8_RESULT line, got:\n${run.lines.join('\n')}`);
        assert.deepStrictEqual(run.result, r.expect, `run ${i + 1}`);
      }
      if (c.check) assert.deepStrictEqual(await c.check(ctx), c.checkExpect ?? true);
    } finally {
      ego.restore();
      await browser.closePage(tab);
    }
  });
}

test('#20 static: data-only SITES, no capture or exit calls, one PARAMS block, size budget', () => {
  const src = readFileSync(templatePath(), 'utf8');
  const sites = src.match(/\/\/ === M3X8 SITES BEGIN ===\n([\s\S]*?)\/\/ === M3X8 SITES END ===\n/);
  assert.ok(sites, 'SITES block markers');
  const value = new Function(`${sites[1]}; return SITES;`)();
  assert.ok(Array.isArray(value));
  assert.deepStrictEqual(value, JSON.parse(JSON.stringify(value)), 'SITES must be plain data');
  for (const banned of ['captureScreenshot', 'screenshot', 'process.exit']) {
    assert.equal(src.includes(banned), false, `template mentions ${banned}`);
  }
  assert.equal(src.split('// === M3X8 PARAMS BEGIN ===').length, 2);
  assert.equal(src.split('// === M3X8 PARAMS END ===').length, 2);
  assert.match(src.slice(0, 1500), /Example[\s\S]*const PARAMS = \{ action: 'probe', spaceId: 18 \};/);
  const size = Buffer.byteLength(src);
  assert.ok(size <= 32768, `template is ${size} bytes, budget 32768`);
});
