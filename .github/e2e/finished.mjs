// Behavior lock for saying a note is finished, and for what a page says about it
// when it is shown again.
//
// The control at the end of a note and the sign on the note's row beside it are
// drawn by the server, and a press changes both where they stand: the page is
// not loaded again, and a press that was not kept leaves them as they were and
// says so. A page the browser hands back draws what was finished on the visit
// before, so the module reads it again when a page loads and when one returns
// from the back/forward cache.
//
// The page of the visit before is served to the browser as the server drew it
// then, and the return from the back/forward cache is the event the browser
// sends for one, because Chrome refuses that cache under this automation.
//
// It takes back what it finishes, so it leaves nothing on the fixture.
//
// Env: YOMIHON_BASE, PAGE_PATH and MUTATE. MUTATE=list prints every self-test mode.
import { arrived } from './support/arrival.mjs';
import { chromium } from 'playwright-core';

import { baseUrl as BASE } from './support/base.mjs';
const MUTATE = process.env.MUTATE || '';
const PAGE = process.env.PAGE_PATH || '/notes/Course/C02.md';
const REL = decodeURIComponent(PAGE.slice('/notes/'.length));
const DEADLINE = 3000;

const SITES = [
  'a-press-changes-the-page-it-is-on',
  'a-press-not-kept-says-so-and-changes-nothing',
  'a-page-of-the-visit-before-is-read-again',
  'a-persisted-show-is-read-again',
  'an-older-answer-does-not-undo-a-press',
];

// Each mutation removes one decision from the module and names the assertion
// that is there to notice. A needle has to match exactly once.
const MUTATIONS = {
  'leave-the-row-out-of-a-press': {
    target: SITES[0],
    needle: 'if (sign.dataset.finishedNote === path) sign.hidden = !finished;',
    replacement: '',
  },
  'draw-a-press-that-was-not-kept': {
    target: SITES[1],
    needle: 'stored = response.ok;',
    replacement: 'stored = true;',
  },
  'say-nothing-of-a-press-that-was-not-kept': {
    target: SITES[1],
    needle: 'said.textContent = control.dataset.finishFailed;',
    replacement: '',
  },
  'never-read-when-a-page-loads': {
    target: SITES[2],
    needle: '  recall();\n  window.addEventListener',
    replacement: '  window.addEventListener',
  },
  'ignore-a-persisted-show': {
    target: SITES[3],
    needle: 'if (event.persisted) recall();',
    replacement: '',
  },
  'draw-an-answer-older-than-a-press': {
    target: SITES[4],
    needle: 'if (presses !== asked) return;',
    replacement: '',
  },
};

if (MUTATE === 'list') {
  for (const name of Object.keys(MUTATIONS)) console.log(name);
  process.exit(0);
}
if (MUTATE && !Object.hasOwn(MUTATIONS, MUTATE)) {
  console.error(`finished: unknown MUTATE mode ${MUTATE}`);
  process.exit(2);
}

class LockFired extends Error {
  constructor(site, message) {
    super(`FAIL finished: ${message}`);
    this.site = site;
  }
}
const broken = (message) => { throw new Error(`BROKEN finished: ${message}`); };

// What the page says of the note: whether its control is pressed, whether its
// row carries the sign, and what is said under the control.
const drawn = (rel) => {
  const control = document.querySelector('[data-finish-control]');
  const sign = [...document.querySelectorAll('[data-finished-note]')].find((row) => row.dataset.finishedNote === rel);
  return {
    pressed: control?.querySelector('button').getAttribute('aria-pressed') ?? 'no control',
    signed: sign ? !sign.hidden : 'no row',
    said: control?.querySelector('.y-reply').textContent.trim() ?? '',
    same: window.__same === true,
  };
};
const read = (page) => page.evaluate(drawn, REL);
const says = (state, finished) => state.pressed === String(finished) && state.signed === finished;

const browser = await chromium.launch({ channel: 'chrome', headless: true });
const context = await browser.newContext({ viewport: { width: 1280, height: 800 } });
const finishedPath = `${BASE}/finished/${PAGE.slice('/notes/'.length)}`;
const keep = async (finished) => {
  const response = await (finished ? context.request.put(finishedPath) : context.request.delete(finishedPath));
  if (response.status() !== 204) broken(`${finished ? 'PUT' : 'DELETE'} ${finishedPath} answered ${response.status()}, want 204`);
};

// settles waits for the page to say what is wanted and fails at site when it
// does not come to say it.
const settles = async (page, site, finished, when) => {
  await page.waitForFunction(`(${drawn})(${JSON.stringify(REL)}).pressed === '${finished}' && (${drawn})(${JSON.stringify(REL)}).signed === ${finished}`, null, { timeout: DEADLINE }).catch(() => {});
  const state = await read(page);
  if (!says(state, finished)) throw new LockFired(site, `${when} the page says ${JSON.stringify(state)}, want finished = ${finished}`);
  return state;
};
const press = async (page) => {
  const answered = page.waitForResponse((response) => new URL(response.url()).pathname.startsWith('/finished/'));
  await page.locator('[data-finish-control] button').click();
  await answered;
};

const loads = [];
try {
  if (MUTATE) {
    const { needle, replacement } = MUTATIONS[MUTATE];
    await context.route('**/static/finished.js*', async (route) => {
      const response = await route.fetch();
      const source = await response.text();
      loads.push(source.split(needle).length - 1);
      await route.fulfill({ response, body: source.replace(needle, replacement) });
    });
  }
  await keep(false);
  const page = await context.newPage();
  const opened = async () => {
    await page.goto(BASE + PAGE, { waitUntil: 'load' });
    await arrived(page);
  };

  // 1. A press, and a press that takes it back, on the page as it stands.
  await opened();
  const before = await read(page);
  if (!says(before, false)) broken(`${PAGE} opens on ${JSON.stringify(before)} with nothing finished`);
  await page.evaluate(() => { window.__same = true; });
  for (const finished of [true, false, true]) {
    await press(page);
    const state = await settles(page, SITES[0], finished, 'after a press');
    if (!state.same) throw new LockFired(SITES[0], 'a press loaded the page again');
  }
  await opened();
  await settles(page, SITES[0], true, 'opened again after a press');

  // 2. A press that was not kept.
  await context.route('**/finished/**', (route) => route.fulfill({ status: 500, body: '' }));
  await press(page);
  await page.waitForFunction(() => document.querySelector('[data-finish-control] .y-reply').textContent !== '', null, { timeout: DEADLINE }).catch(() => {});
  const refused = await read(page);
  if (!says(refused, true) || refused.said === '') {
    throw new LockFired(SITES[1], `after a press that was not kept the page says ${JSON.stringify(refused)}, want it still finished and a sentence saying so`);
  }
  await context.unroute('**/finished/**');

  // 3. The document of the visit before, which draws the note finished.
  const stale = await (await context.request.get(BASE + PAGE)).text();
  if (!stale.includes('aria-pressed="true"')) broken('the document of the visit before does not draw the note finished');
  await keep(false);
  await page.route(BASE + PAGE, (route) => route.fulfill({ contentType: 'text/html; charset=utf-8', body: stale }));
  await opened();
  await settles(page, SITES[2], false, 'handed back after the note stopped being finished');
  await page.unroute(BASE + PAGE);

  // 4. A page that returns from the back/forward cache.
  await keep(true);
  await page.evaluate(() => window.dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })));
  await settles(page, SITES[3], true, 'returned from the back/forward cache after the note was finished');

  // 5. An answer that began before a press is let through after it.
  await keep(false);
  let letThrough;
  const asked = new Promise((resolve) => {
    page.route(`${BASE}/finished`, (route) => {
      letThrough = () => route.fulfill({ contentType: 'application/json', body: '[]' });
      resolve();
    });
  });
  await opened();
  await asked;
  await press(page);
  await settles(page, SITES[0], true, 'after a press');
  const late = page.waitForResponse(`${BASE}/finished`);
  await letThrough();
  await (await late).finished();
  await page.evaluate(() => new Promise((resolve) => { requestAnimationFrame(() => requestAnimationFrame(resolve)); }));
  const after = await read(page);
  if (!says(after, true)) throw new LockFired(SITES[4], `an answer that began before a press was drawn after it: the page says ${JSON.stringify(after)}`);

  if (MUTATE) throw new Error(`MUTATE ${MUTATE} was not caught; the module matched [${loads}]`);
  console.log('PASS finished: a press, a refused press, and pages shown again say what is finished now');
} catch (err) {
  console.error(err instanceof LockFired ? err.message : err);
  if (MUTATE && err instanceof LockFired) {
    if (loads.length === 0 || loads.some((hits) => hits !== 1)) console.log(`MUTATE-RESULT: not-applied ${MUTATE}`);
    else if (err.site === MUTATIONS[MUTATE].target) console.log(`MUTATE-RESULT: caught ${MUTATE}`);
    else console.error(`no catch: ${MUTATE} targets ${MUTATIONS[MUTATE].target}, but ${err.site} fired first`);
  }
  process.exitCode = 1;
} finally {
  await keep(false).catch(() => {});
  await browser.close();
}
