// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.

// Acceptance cases for the webmail template. Each case opens one fixture,
// runs the template once with params, and compares the whole M3X8_RESULT
// object. The numbers match the m3x8 plan.
//
// Fields: id, title, fixture (file under fixtures/), query, host (defaults to
// mail.example.test), params (spaceId is added by the runner), ownership,
// tamper, expect (whole object); or runs: [{params, expect}] for several runs
// on one page. check(ctx) returns a value compared with checkExpect (default
// true); ctx has calls, fixture() (window.__m3x8) and leftovers().
import { createHash } from 'node:crypto';
import { gzipSync } from 'node:zlib';

// att builds a template attachment; badSha corrupts the checksum.
function att(name, text, badSha = false) {
  const data = Buffer.from(text);
  const sha256 = badSha ? '0'.repeat(64) : createHash('sha256').update(data).digest('hex');
  return { name, gzb64: gzipSync(data).toString('base64'), sha256 };
}

const generic = { provider: 'generic', loggedIn: true };
const netease = { provider: 'netease', loggedIn: true };
const SUBJECT = 'Weekly notes';
const BODY = 'Line one\nLine two';
const composed = (extra) => ({
  ...generic, composeOpen: true, recipientCount: 0, subjectLength: SUBJECT.length, bodyLength: BODY.length, attachments: [], ...extra,
});
const loggedOut = {
  provider: 'generic', loggedIn: false, composeOpen: false,
  recipientCount: 0, subjectLength: 0, bodyLength: 0, attachments: [],
};

export const cases = [
  {
    id: '#1', title: 'probe on a sign-in page reports loggedIn false',
    fixture: 'login.html', params: { action: 'probe' },
    expect: { ok: true, action: 'probe', probe: loggedOut },
  },
  {
    id: '#2a', title: 'compose refuses when not logged in',
    fixture: 'login.html', params: { action: 'compose', subject: 's', body: 'b' },
    expect: { ok: false, action: 'compose', error: 'not_logged_in', probe: loggedOut },
  },
  {
    id: '#2b', title: 'send refuses when not logged in',
    fixture: 'login.html', params: { action: 'send', subject: 's', body: 'b' },
    expect: { ok: false, action: 'send', error: 'not_logged_in', probe: loggedOut },
  },
  {
    id: '#14', title: 'two composers are ambiguous',
    fixture: 'generic.html', query: 'twoComposers', params: { action: 'probe' },
    expect: { ok: false, action: 'probe', error: 'ambiguous', what: 'composer' },
  },
  {
    id: '#16', title: 'a composer without a recognisable send control is unsupported',
    fixture: 'unknown.html', params: { action: 'probe' },
    expect: { ok: false, action: 'probe', error: 'unsupported', missing: ['send'] },
  },
  {
    id: '#3', title: 'probe with no composer open',
    fixture: 'generic.html', params: { action: 'probe' },
    expect: {
      ok: true, action: 'probe',
      probe: { ...generic, composeOpen: false, recipientCount: 0, subjectLength: 0, bodyLength: 0, attachments: [] },
    },
  },
  {
    id: '#3b', title: 'probe counts address chips only inside the composer',
    fixture: 'generic.html', query: 'open&chips=2', params: { action: 'probe' },
    expect: {
      ok: true, action: 'probe',
      probe: { ...generic, composeOpen: true, recipientCount: 2, subjectLength: 0, bodyLength: 0, attachments: [] },
    },
  },
  {
    id: '#4', title: 'compose opens the composer, writes, waits out a 3 s upload, saves the draft',
    fixture: 'generic.html', query: 'upload=3s',
    params: { action: 'compose', subject: SUBJECT, body: BODY, attachments: [att('a.md', '# a\n')] },
    expect: {
      ok: true, action: 'compose', opened: true, wrote: { subject: true, body: true },
      uploadedNow: ['a.md'], draftSaved: true, probe: composed({ attachments: [{ name: 'a.md', uploaded: true }] }),
    },
    check: async ctx => ({ ...(await ctx.fixture()), leftovers: ctx.leftovers() }),
    checkExpect: { subjectWrites: 1, bodyWrites: 1, uploads: ['a.md'], sendClicks: 0, leftovers: [] },
  },
  {
    id: '#5', title: 'compose reuses an open composer and keeps its address chips',
    fixture: 'generic.html', query: 'open&chips=2',
    params: { action: 'compose', subject: SUBJECT, body: BODY },
    expect: {
      ok: true, action: 'compose', opened: false, wrote: { subject: true, body: true },
      uploadedNow: [], draftSaved: true, probe: composed({ recipientCount: 2 }),
    },
  },
  {
    id: '#6', title: 'a failed upload stops compose and removes the temp files',
    fixture: 'generic.html', query: 'open&upload=fail',
    params: { action: 'compose', subject: SUBJECT, body: BODY, attachments: [att('a.md', '# a\n')] },
    expect: { ok: false, action: 'compose', error: 'attachment_failed', name: 'a.md', reason: 'upload_error' },
    check: async ctx => ({ sendClicks: (await ctx.fixture()).sendClicks, leftovers: ctx.leftovers() }),
    checkExpect: { sendClicks: 0, leftovers: [] },
  },
  {
    id: '#7', title: 'a checksum mismatch stops compose before anything is written',
    fixture: 'generic.html', query: 'open',
    params: { action: 'compose', subject: SUBJECT, body: BODY, attachments: [att('a.md', '# a\n', true)] },
    expect: { ok: false, action: 'compose', error: 'attachment_failed', name: 'a.md', reason: 'sha256' },
    check: async ctx => ({ ...(await ctx.fixture()), leftovers: ctx.leftovers() }),
    checkExpect: { subjectWrites: 0, bodyWrites: 0, uploads: [], sendClicks: 0, leftovers: [] },
  },
  {
    id: '#22', title: 'compose in batches: a second run uploads only the new file and rewrites nothing',
    fixture: 'generic.html', query: 'open',
    runs: [
      {
        params: { action: 'compose', subject: SUBJECT, body: BODY, attachments: [att('a.md', '# a\n')] },
        expect: {
          ok: true, action: 'compose', opened: false, wrote: { subject: true, body: true },
          uploadedNow: ['a.md'], draftSaved: true, probe: composed({ attachments: [{ name: 'a.md', uploaded: true }] }),
        },
      },
      {
        params: { action: 'compose', subject: SUBJECT, body: BODY, attachments: [att('b.md', '# b\n')] },
        expect: {
          ok: true, action: 'compose', opened: false, wrote: { subject: false, body: false },
          uploadedNow: ['b.md'], draftSaved: true, probe: composed({ attachments: [{ name: 'b.md', uploaded: true }] }),
        },
      },
      {
        params: { action: 'compose', subject: SUBJECT, body: BODY, attachments: [att('b.md', '# b\n')], saveDraft: false },
        expect: {
          ok: true, action: 'compose', opened: false, wrote: { subject: false, body: false },
          uploadedNow: [], draftSaved: false, probe: composed({ attachments: [{ name: 'b.md', uploaded: true }] }),
        },
      },
    ],
    check: async ctx => ({ ...(await ctx.fixture()), leftovers: ctx.leftovers() }),
    checkExpect: { subjectWrites: 1, bodyWrites: 1, uploads: ['a.md', 'b.md'], sendClicks: 0, leftovers: [] },
  },
  {
    id: '#8', title: 'send clicks once and the generic words alone read success after 4.5 s',
    fixture: 'generic.html', query: 'open&chips=1&fill&success=5s',
    params: { action: 'send', subject: SUBJECT, body: BODY },
    expect: {
      ok: true, action: 'send', sent: true, waitedSec: 5,
      signals: { success: true, failure: false, dialog: false, composerGone: true },
    },
    check: async ctx => (await ctx.fixture()).sendClicks, checkExpect: 1,
  },
  {
    id: '#9', title: 'no recipient: precheck fails and nothing is clicked',
    fixture: 'generic.html', query: 'open&fill',
    params: { action: 'send', subject: SUBJECT, body: BODY },
    expect: { ok: false, action: 'send', error: 'precheck_failed', reasons: ['no_recipient'], probe: composed() },
    check: async ctx => (await ctx.fixture()).sendClicks, checkExpect: 0,
  },
  {
    id: '#10', title: 'two unexplained send controls: probe is ambiguous, send refuses without clicking',
    fixture: 'generic.html', query: 'open&chips=1&fill&twoSend',
    runs: [
      { params: { action: 'probe' }, expect: { ok: false, action: 'probe', error: 'ambiguous', what: 'send' } },
      {
        params: { action: 'send', subject: SUBJECT, body: BODY },
        expect: {
          ok: false, action: 'send', error: 'precheck_failed', reasons: ['send_control_count'], sendCount: 2,
          probe: composed({ recipientCount: 1 }),
        },
      },
    ],
    check: async ctx => (await ctx.fixture()).sendClicks, checkExpect: 0,
  },
  {
    id: '#11', title: 'a failure notice after the click reads sent false',
    fixture: 'generic.html', query: 'open&chips=1&fill&sendResult=fail',
    params: { action: 'send', subject: SUBJECT, body: BODY },
    expect: {
      ok: true, action: 'send', sent: false, waitedSec: 1,
      signals: { success: false, failure: true, dialog: false, composerGone: false },
    },
    check: async ctx => (await ctx.fixture()).sendClicks, checkExpect: 1,
  },
  {
    id: '#12', title: 'a dialog after the click stops polling with sent unknown',
    fixture: 'generic.html', query: 'open&chips=1&fill&sendResult=dialog',
    params: { action: 'send', subject: SUBJECT, body: BODY },
    expect: {
      ok: true, action: 'send', sent: 'unknown', waitedSec: 1,
      signals: { success: false, failure: false, dialog: true, composerGone: false },
    },
    check: async ctx => (await ctx.fixture()).sendClicks, checkExpect: 1,
  },
  {
    id: '#13', title: 'no signal within 20 s reads sent unknown',
    fixture: 'generic.html', query: 'open&chips=1&fill&sendResult=never',
    params: { action: 'send', subject: SUBJECT, body: BODY },
    expect: {
      ok: true, action: 'send', sent: 'unknown', waitedSec: 20,
      signals: { success: false, failure: false, dialog: false, composerGone: false },
    },
    check: async ctx => (await ctx.fixture()).sendClicks, checkExpect: 1,
  },
  {
    id: '#23', title: 'a success notice already on the page before the click does not count',
    fixture: 'generic.html', query: 'open&chips=1&fill&sendResult=never&staleToast',
    params: { action: 'send', subject: SUBJECT, body: BODY },
    expect: {
      ok: true, action: 'send', sent: 'unknown', waitedSec: 20,
      signals: { success: false, failure: false, dialog: false, composerGone: false },
    },
    check: async ctx => (await ctx.fixture()).sendClicks, checkExpect: 1,
  },
  {
    id: '#28', title: 'send with an attachment name missing from the composer: attachments_mismatch, no click',
    fixture: 'generic.html', query: 'open&chips=1&fill',
    params: { action: 'send', subject: SUBJECT, body: BODY, attachments: [{ name: 'a.md' }] },
    expect: {
      ok: false, action: 'send', error: 'precheck_failed', reasons: ['attachments_mismatch'], probe: composed({ recipientCount: 1 }),
    },
    check: async ctx => (await ctx.fixture()).sendClicks, checkExpect: 0,
  },
  {
    id: '#29', title: 'send while an upload is still running: attachment_not_uploaded, no click',
    fixture: 'generic.html', query: 'open&chips=1&fill&upload=hang',
    runs: [
      {
        params: { action: 'compose', subject: SUBJECT, body: BODY, attachments: [att('a.md', '# a\n')], uploadTimeoutSec: 1 },
        expect: { ok: false, action: 'compose', error: 'attachment_failed', name: 'a.md', reason: 'timeout' },
      },
      {
        params: { action: 'send', subject: SUBJECT, body: BODY, attachments: [{ name: 'a.md' }] },
        expect: {
          ok: false, action: 'send', error: 'precheck_failed', reasons: ['attachment_not_uploaded'],
          probe: composed({ recipientCount: 1, attachments: [{ name: 'a.md', uploaded: false }] }),
        },
      },
    ],
    check: async ctx => ({ sendClicks: (await ctx.fixture()).sendClicks, leftovers: ctx.leftovers() }),
    checkExpect: { sendClicks: 0, leftovers: [] },
  },
  {
    id: '#17', title: 'netease: mail.163.com with site auto picks the overlay and counts address blocks',
    fixture: 'netease.html', host: 'mail.163.com', query: 'open&chips=2', params: { action: 'probe' },
    expect: {
      ok: true, action: 'probe',
      probe: { ...netease, composeOpen: true, recipientCount: 2, subjectLength: 0, bodyLength: 0, attachments: [] },
    },
  },
  {
    id: '#18', title: 'netease: top and bottom send buttons, the bottom one is clicked once, success after 4.5 s',
    fixture: 'netease.html', host: 'mail.163.com', query: 'open&chips=1&fill&success=5s',
    params: { action: 'send', subject: SUBJECT, body: BODY },
    expect: {
      ok: true, action: 'send', sent: true, waitedSec: 5,
      signals: { success: true, failure: false, dialog: false, composerGone: true },
    },
    check: async ctx => (await ctx.fixture()).sendWhich, checkExpect: ['bottom'],
  },
  {
    id: '#19', title: 'netease: compose opens through the LI entry and writes the iframe body',
    fixture: 'netease.html', host: 'mail.163.com',
    params: { action: 'compose', subject: SUBJECT, body: BODY, attachments: [att('a.md', '# a\n')] },
    expect: {
      ok: true, action: 'compose', opened: true, wrote: { subject: true, body: true },
      uploadedNow: ['a.md'], draftSaved: true,
      probe: {
        ...netease, composeOpen: true, recipientCount: 0, subjectLength: SUBJECT.length, bodyLength: BODY.length,
        attachments: [{ name: 'a.md', uploaded: true }],
      },
    },
    check: async ctx => ({ ...(await ctx.fixture()), leftovers: ctx.leftovers() }),
    checkExpect: { uploads: ['a.md'], sendClicks: 0, sendWhich: [], leftovers: [] },
  },
  {
    id: '#36', title: 'netease: draft fallback is scoped to the active compose window',
    fixture: 'netease.html', host: 'mail.163.com', query: 'open&trackDraft=1',
    params: { action: 'compose', subject: SUBJECT, body: BODY },
    expect: {
      ok: true, action: 'compose', opened: false, wrote: { subject: true, body: true },
      uploadedNow: [], draftSaved: true,
      probe: { ...netease, composeOpen: true, recipientCount: 0, subjectLength: SUBJECT.length, bodyLength: BODY.length, attachments: [] },
    },
    check: async ctx => {
      const state = await ctx.fixture();
      return { draftClicks: state.draftClicks, sendClicks: state.sendClicks, sendWhich: state.sendWhich };
    },
    checkExpect: { draftClicks: 1, sendClicks: 0, sendWhich: [] },
  },
  {
    id: '#37', title: 'netease: multiple visible scopes in the nearest compose ancestor are unavailable',
    fixture: 'netease.html', host: 'mail.163.com', query: 'open&trackDraft=1&extraToolbar=1',
    params: { action: 'compose', subject: SUBJECT, body: BODY },
    expect: {
      ok: true, action: 'compose', opened: false, wrote: { subject: true, body: true },
      uploadedNow: [], draftSaved: 'unavailable',
      probe: { ...netease, composeOpen: true, recipientCount: 0, subjectLength: SUBJECT.length, bodyLength: BODY.length, attachments: [] },
    },
    check: async ctx => {
      const state = await ctx.fixture();
      return { draftClicks: state.draftClicks, sendClicks: state.sendClicks };
    },
    checkExpect: { draftClicks: 0, sendClicks: 0 },
  },
  {
    id: '#38', title: 'netease: no visible toolbar scopes fails closed',
    fixture: 'netease.html', host: 'mail.163.com', query: 'open&trackDraft=1&hideToolbars=1',
    params: { action: 'compose', subject: SUBJECT, body: BODY },
    expect: {
      ok: true, action: 'compose', opened: false, wrote: { subject: true, body: true },
      uploadedNow: [], draftSaved: 'unavailable',
      probe: { ...netease, composeOpen: true, recipientCount: 0, subjectLength: SUBJECT.length, bodyLength: BODY.length, attachments: [] },
    },
    check: async ctx => ({ draftClicks: (await ctx.fixture()).draftClicks, sendClicks: (await ctx.fixture()).sendClicks }),
    checkExpect: { draftClicks: 0, sendClicks: 0 },
  },
  {
    id: '#39', title: 'netease: a unique scope without a draft button fails closed',
    fixture: 'netease.html', host: 'mail.163.com', query: 'open&trackDraft=1&noDraft=1',
    params: { action: 'compose', subject: SUBJECT, body: BODY },
    expect: {
      ok: true, action: 'compose', opened: false, wrote: { subject: true, body: true },
      uploadedNow: [], draftSaved: 'unavailable',
      probe: { ...netease, composeOpen: true, recipientCount: 0, subjectLength: SUBJECT.length, bodyLength: BODY.length, attachments: [] },
    },
    check: async ctx => ({ draftClicks: (await ctx.fixture()).draftClicks, sendClicks: (await ctx.fixture()).sendClicks }),
    checkExpect: { draftClicks: 0, sendClicks: 0 },
  },
  {
    id: '#40', title: 'netease: the real 163 save hint (成功保存到草稿箱) counts as draftSaved',
    fixture: 'netease.html', host: 'mail.163.com', query: 'open&trackDraft=1&draftHint=163',
    params: { action: 'compose', subject: SUBJECT, body: BODY },
    expect: {
      ok: true, action: 'compose', opened: false, wrote: { subject: true, body: true },
      uploadedNow: [], draftSaved: true,
      probe: { ...netease, composeOpen: true, recipientCount: 0, subjectLength: SUBJECT.length, bodyLength: BODY.length, attachments: [] },
    },
    check: async ctx => ({ draftClicks: (await ctx.fixture()).draftClicks, sendClicks: (await ctx.fixture()).sendClicks }),
    checkExpect: { draftClicks: 1, sendClicks: 0 },
  },
  {
    id: '#30', title: 'netease: only the to row counts, not the cc and bcc rows',
    fixture: 'netease.html', host: 'mail.163.com', query: 'open&chips=2&cc=1&bcc=1', params: { action: 'probe' },
    expect: {
      ok: true, action: 'probe',
      probe: { ...netease, composeOpen: true, recipientCount: 2, subjectLength: 0, bodyLength: 0, attachments: [] },
    },
  },
  {
    id: '#31', title: 'netease: an empty to row with a cc address is no_recipient, no click',
    fixture: 'netease.html', host: 'mail.163.com', query: 'open&chips=0&cc=1&fill',
    params: { action: 'send', subject: SUBJECT, body: BODY },
    expect: {
      ok: false, action: 'send', error: 'precheck_failed', reasons: ['no_recipient'],
      probe: { ...netease, composeOpen: true, recipientCount: 0, subjectLength: SUBJECT.length, bodyLength: BODY.length, attachments: [] },
    },
    check: async ctx => (await ctx.fixture()).sendClicks, checkExpect: 0,
  },
  {
    id: '#32', title: 'netease: a body with a blank line matches the editor\'s paragraphs and is sent',
    fixture: 'netease.html', host: 'mail.163.com', query: 'open&chips=1&fill&gap',
    params: { action: 'send', subject: SUBJECT, body: 'Line one\n\nLine two' },
    expect: {
      ok: true, action: 'send', sent: true, waitedSec: 1,
      signals: { success: true, failure: false, dialog: false, composerGone: true },
    },
    check: async ctx => (await ctx.fixture()).sendClicks, checkExpect: 1,
  },
  {
    id: '#24', title: 'the same page off the netease hosts is generic, so two send buttons are ambiguous',
    fixture: 'netease.html', query: 'open&chips=1&plainTo&bars=inside', params: { action: 'probe' },
    expect: { ok: false, action: 'probe', error: 'ambiguous', what: 'send' },
  },
  {
    id: '#27', title: 'netease: a sign-in form inside a cross-origin iframe reads loggedIn false',
    fixture: 'netease.html', host: 'mail.163.com', query: 'login', params: { action: 'probe' },
    expect: { ok: true, action: 'probe', probe: { ...loggedOut, provider: 'netease' } },
  },
  {
    id: '#27b', title: 'the same sign-in page off the netease hosts has no hint and reads unsupported',
    fixture: 'netease.html', query: 'login', params: { action: 'probe' },
    expect: { ok: false, action: 'probe', error: 'unsupported', missing: ['compose'] },
  },
  {
    id: '#15', title: 'a space the user controls is refused without touching the page',
    fixture: 'generic.html', ownership: 'user', params: { action: 'probe' },
    expect: { ok: false, action: 'probe', error: 'user_has_control' },
    check: ({ calls }) => calls,
    checkExpect: [],
  },
  {
    id: '#21', title: 'text leaking through a count field is caught by the output whitelist',
    fixture: 'generic.html', query: 'open&chips=1', params: { action: 'probe' },
    tamper: (method, params, result) => {
      if (method === 'Runtime.evaluate' && params.expression.includes('m3x8Scan') && result?.result?.value) {
        result.result.value.recipientCount = 'leak@example.test';
      }
      return result;
    },
    expect: { ok: false, action: 'probe', error: 'script_error', stage: 'emit' },
  },
  {
    id: '#33', title: 'probe reports only the attachment names it is given',
    fixture: 'generic.html', query: 'open',
    runs: [
      {
        params: { action: 'compose', subject: SUBJECT, body: BODY, attachments: [att('a.md', '# a\n')] },
        expect: {
          ok: true, action: 'compose', opened: false, wrote: { subject: true, body: true },
          uploadedNow: ['a.md'], draftSaved: true, probe: composed({ attachments: [{ name: 'a.md', uploaded: true }] }),
        },
      },
      { params: { action: 'probe' }, expect: { ok: true, action: 'probe', probe: composed() } },
      {
        params: { action: 'probe', attachments: [{ name: 'a.md' }, { name: 'b.md' }] },
        expect: { ok: true, action: 'probe', probe: composed({ attachments: [{ name: 'a.md', uploaded: true }] }) },
      },
    ],
  },
  {
    id: '#34', title: 'netease: 服务器连接错误 on the entry is a failed upload, and send does not click',
    fixture: 'netease.html', host: 'mail.163.com', query: 'open&chips=1&fill&upload=connfail',
    runs: [
      {
        params: { action: 'compose', subject: SUBJECT, body: BODY, attachments: [att('a.md', '# a\n')] },
        expect: { ok: false, action: 'compose', error: 'attachment_failed', name: 'a.md', reason: 'upload_error' },
      },
      {
        params: { action: 'send', subject: SUBJECT, body: BODY, attachments: [{ name: 'a.md' }] },
        expect: {
          ok: false, action: 'send', error: 'precheck_failed', reasons: ['attachment_not_uploaded'],
          probe: {
            ...netease, composeOpen: true, recipientCount: 1, subjectLength: SUBJECT.length, bodyLength: BODY.length,
            attachments: [{ name: 'a.md', uploaded: false }],
          },
        },
      },
    ],
    check: async ctx => ({ sendClicks: (await ctx.fixture()).sendClicks, leftovers: ctx.leftovers() }),
    checkExpect: { sendClicks: 0, leftovers: [] },
  },
  {
    id: '#35', title: 'netease: a 续传 link beside the entry is a failed upload whatever its text says',
    fixture: 'netease.html', host: 'mail.163.com', query: 'open&chips=1&fill&upload=retry',
    runs: [
      {
        params: { action: 'compose', subject: SUBJECT, body: BODY, attachments: [att('a.md', '# a\n')] },
        expect: { ok: false, action: 'compose', error: 'attachment_failed', name: 'a.md', reason: 'upload_error' },
      },
      {
        params: { action: 'probe', attachments: [{ name: 'a.md' }] },
        expect: {
          ok: true, action: 'probe',
          probe: {
            ...netease, composeOpen: true, recipientCount: 1, subjectLength: SUBJECT.length, bodyLength: BODY.length,
            attachments: [{ name: 'a.md', uploaded: false }],
          },
        },
      },
      {
        params: { action: 'send', subject: SUBJECT, body: BODY, attachments: [{ name: 'a.md' }] },
        expect: {
          ok: false, action: 'send', error: 'precheck_failed', reasons: ['attachment_not_uploaded'],
          probe: {
            ...netease, composeOpen: true, recipientCount: 1, subjectLength: SUBJECT.length, bodyLength: BODY.length,
            attachments: [{ name: 'a.md', uploaded: false }],
          },
        },
      },
    ],
    check: async ctx => ({ sendClicks: (await ctx.fixture()).sendClicks, leftovers: ctx.leftovers() }),
    checkExpect: { sendClicks: 0, leftovers: [] },
  },
];
