#!/usr/bin/env node
// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.

// pack.mjs fills the webmail template's PARAMS block and writes ready-to-run
// ego_script sources. For compose it gzips, base64-encodes and checksums each
// attachment; when one source would pass the script budget (64 KiB), the
// files are split greedily, in the order given, across compose-1.mjs,
// compose-2.mjs, ... Run them in turn: the template reuses the open composer
// and skips attachments already listed. For send only the names are packed.
//
//   node docs/ego-webmail/pack.mjs --action compose --space 18 \
//     --subject-file s.txt --body-file b.txt [--site auto] [--tab label] \
//     --out out/ file...
//
// stdout: one line per source, `<name> <bytes> bytes: <attachment names>`.
// Exit 1 on bad arguments; exit 2 with `too large: <name>` when one file does
// not fit in a source on its own. --budget N overrides 65536 (tests only).
import { createHash } from 'node:crypto';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { basename, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';

const TEMPLATE = fileURLToPath(new URL('./webmail.mjs', import.meta.url));
const BLOCK = /\/\/ === M3X8 PARAMS BEGIN ===\n[\s\S]*?\/\/ === M3X8 PARAMS END ===\n/g;
const VALUE = ['--action', '--space', '--subject-file', '--body-file', '--site', '--tab', '--out', '--budget'];

function usage(msg) {
  console.error(`pack: ${msg}`);
  return 1;
}

function parse(argv) {
  const o = { files: [] };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (!a.startsWith('--')) { o.files.push(a); continue; }
    if (!VALUE.includes(a) || i + 1 >= argv.length) throw new Error(`unknown or incomplete option ${a}`);
    o[a.slice(2)] = argv[++i];
  }
  return o;
}

function main(argv) {
  let o;
  try { o = parse(argv); } catch (e) { return usage(e.message); }
  const action = o.action ?? 'compose';
  if (!['probe', 'compose', 'send'].includes(action)) return usage('--action must be probe, compose or send');
  const spaceId = Number(o.space);
  if (!Number.isSafeInteger(spaceId) || spaceId <= 0) return usage('--space must be a positive integer');
  if (!o.out) return usage('--out <dir> is required');
  const budget = o.budget === undefined ? 65536 : Number(o.budget);
  if (!Number.isSafeInteger(budget) || budget <= 0) return usage('--budget must be a positive integer');
  if (action === 'probe' && o.files.length) return usage('probe takes no files');
  const names = o.files.map(f => basename(f));
  if (new Set(names).size !== names.length) return usage('two files share a name');

  const src = readFileSync(TEMPLATE, 'utf8');
  if (src.match(BLOCK)?.length !== 1) return usage('template must have exactly one PARAMS block');
  const base = { action, spaceId };
  if (o.tab) base.tab = o.tab;
  if (o.site) base.site = o.site;
  if (action !== 'probe') {
    base.subject = o['subject-file'] ? readFileSync(o['subject-file'], 'utf8').replace(/\r?\n$/, '') : '';
    base.body = o['body-file'] ? readFileSync(o['body-file'], 'utf8').replace(/\r?\n$/, '') : '';
  }
  const fill = attachments => src.replace(BLOCK, () =>
    `// === M3X8 PARAMS BEGIN ===\nconst PARAMS = ${JSON.stringify({ ...base, attachments })};\n// === M3X8 PARAMS END ===\n`);
  const size = text => Buffer.byteLength(text);

  const entries = o.files.map((f, i) => {
    if (action === 'send') return { name: names[i] };
    const data = readFileSync(f);
    return { name: names[i], gzb64: gzipSync(data, { level: 9 }).toString('base64'), sha256: createHash('sha256').update(data).digest('hex') };
  });
  const batches = [];
  let cur = [];
  for (const e of entries) {
    if (size(fill([e])) > budget) { console.log(`too large: ${e.name}`); return 2; }
    if (cur.length && size(fill([...cur, e])) > budget) { batches.push(cur); cur = []; }
    cur.push(e);
  }
  if (cur.length || !batches.length) batches.push(cur);
  // send must see every name in one run; only compose may be split.
  if (action !== 'compose' && batches.length > 1) { console.log('too large: send attachment list'); return 2; }
  if (size(fill(batches[0])) > budget) { console.log('too large: template'); return 2; }

  mkdirSync(o.out, { recursive: true });
  batches.forEach((b, i) => {
    const file = `${action}-${i + 1}.mjs`;
    const text = fill(b);
    writeFileSync(join(o.out, file), text);
    console.log(`${file} ${size(text)} bytes: ${b.map(e => e.name).join(', ')}`);
  });
  return 0;
}

process.exitCode = main(process.argv.slice(2));
