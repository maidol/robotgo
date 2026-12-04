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

// process.exit would end the process before a receipt is written and leave the
// slot fenced. While the user script is loading, record its own calls. Calls
// without a user.mjs frame, such as the runtime ending on an uncaught error,
// pass through and stay unconfirmed.
const NativeError = Error;
const realExit = process.exit;
const userFrame = new URL('user.mjs', import.meta.url).href + ':';
let armed = true;
function fromUserScript() {
  // The script may have changed how stacks are built; do not let that decide.
  const prepare = NativeError.prepareStackTrace, limit = NativeError.stackTraceLimit;
  try {
    if (!Reflect.set(NativeError, 'prepareStackTrace', undefined) ||
      !Reflect.set(NativeError, 'stackTraceLimit', Infinity)) return false;
    return String(new NativeError().stack).includes(userFrame);
  } finally {
    Reflect.set(NativeError, 'prepareStackTrace', prepare);
    Reflect.set(NativeError, 'stackTraceLimit', limit);
  }
}
function guardedExit(...args) {
  let mine = false;
  try { mine = armed && fromUserScript(); } catch {}
  if (!mine) return realExit.apply(process, args);
  armed = false;
  try { record('exited'); } catch {} // Without a receipt the outcome is unknown.
  return realExit.call(process, 1);
}
process.exit = guardedExit;
function disarm() {
  armed = false;
  if (process.exit === guardedExit) Reflect.set(process, 'exit', realExit);
}

try {
  await import('./user.mjs');
} catch (error) {
  disarm();
  record('threw');
  throw error;
}
disarm();
record('returned');
