// Copyright (c) 2016-2026 AtomAI, All rights reserved.
// Licensed under the Apache License, Version 2.0.

// Acceptance cases for the webmail template. Each case opens one fixture,
// runs the template once with params, and compares the whole M3X8_RESULT
// object. The numbers match the m3x8 plan.
//
// Fields: id, title, fixture (file under fixtures/), query, host (defaults to
// mail.example.test), params (spaceId is added by the runner), ownership,
// tamper, expect (whole object), check(ctx) for extra page-side assertions.

const generic = { provider: 'generic', loggedIn: true };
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
    id: '#15', title: 'a space the user controls is refused without touching the page',
    fixture: 'generic.html', ownership: 'user', params: { action: 'probe' },
    expect: { ok: false, action: 'probe', error: 'user_has_control' },
    check: ({ calls }) => calls.length === 0 || `page.cdp called: ${calls.join(',')}`,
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
];
