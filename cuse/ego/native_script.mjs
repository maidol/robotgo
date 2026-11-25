// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.
import { writeFileSync, renameSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const pending = new URL('result-new', import.meta.url);
const receipt = new URL('result', import.meta.url);
function record(status) {
  writeFileSync(pending, status + '\n', {flag:'wx'});
  renameSync(pending, receipt);
}
Object.defineProperty(globalThis, 'ROBOTGO_ARTIFACT_DIR', {
  value:fileURLToPath(new URL('artifacts/', import.meta.url)),
});

try {
  await import('./user.mjs');
} catch (error) {
  record('threw');
  throw error;
}
record('returned');
