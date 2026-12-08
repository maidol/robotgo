// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { after, before, test } from 'node:test';

import { cases } from './cases.mjs';
import { fakeEgo, runTemplate, startBrowser, templatePath } from './harness.mjs';

const SPACE = 7;
let browser;
before(async () => { browser = await startBrowser(); });
after(async () => { await browser?.close(); });

for (const c of cases) {
  test(`${c.id} ${c.title}`, async () => {
    const host = c.host ?? 'mail.example.test';
    const url = `http://${host}:${browser.port}/fixtures/${c.fixture}${c.query ? '?' + c.query : ''}`;
    const tab = await browser.openPage(url);
    const ego = fakeEgo({ spaceId: SPACE, ownership: c.ownership ?? 'agent', tabs: [tab], tamper: c.tamper });
    try {
      const run = await runTemplate({ spaceId: SPACE, ...c.params }, browser.dir);
      assert.equal(run.hits.length, 1, `want exactly one M3X8_RESULT line, got:\n${run.lines.join('\n')}`);
      assert.deepStrictEqual(run.result, c.expect);
      if (c.check) {
        const verdict = await c.check({ calls: ego.calls, page: tab.page, browser });
        assert.equal(verdict, true);
      }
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
  assert.ok(size <= 28672, `template is ${size} bytes, budget 28672`);
});
