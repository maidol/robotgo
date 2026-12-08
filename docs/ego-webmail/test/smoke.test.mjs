// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { test } from 'node:test';

import { fakeEgo, startBrowser } from './harness.mjs';

test('smoke: browser starts, a fixture opens through the Ego stand-ins, browser exits', async () => {
  const browser = await startBrowser();
  let closed = false;
  try {
    const tab = await browser.openPage(`http://mail.example.test:${browser.port}/fixtures/smoke.html`);
    const ego = fakeEgo({ tabs: [tab] });
    try {
      const [space] = await listTaskSpaces();
      assert.equal(space.ownership, 'agent');
      const [t] = await (await taskSpace(space.id)).tabs();
      const r = await t.page.cdp('Runtime.evaluate', { expression: 'document.title', returnByValue: true });
      assert.equal(r.result.value, 'm3x8-smoke');
      assert.deepEqual(ego.calls, ['Runtime.evaluate']);
    } finally {
      ego.restore();
    }
    assert.deepEqual(await browser.close(), { exited: true });
    closed = true;
    assert.equal(existsSync(browser.dir), false);
  } finally {
    if (!closed) await browser.close();
  }
});
