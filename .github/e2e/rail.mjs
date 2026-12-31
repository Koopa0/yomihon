// The left column: folded until the reader opens it, a drawer where it has no
// room beside the text, and, page after page, where the reader left it.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { baseUrl as BASE } from './support/base.mjs';
import { frames } from './support/position.mjs';

const LONG = '/notes/Writing/lessons/long-rail/Rail%20lesson%20';
const FILTER = '#_y-nav-rail [data-nav-filter]';

const browser = await chromium.launch({ channel: 'chrome', headless: true });
const visit = async (path, { rail, width = 1440, height = 800, ...options } = {}) => {
  const context = await browser.newContext({ viewport: { width, height }, reducedMotion: 'reduce', ...options });
  if (rail) await context.addCookies([{ name: 'yomihon_rail', value: rail, url: BASE }]);
  const page = await context.newPage();
  await page.goto(BASE + path);
  return page;
};
const state = (page) => page.evaluate(() => {
  const rail = document.querySelector('#_y-nav-rail');
  const box = rail.getBoundingClientRect();
  const button = document.querySelector('[data-nav-toggle]');
  return {
    shown: rail.checkVisibility({ visibilityProperty: true, opacityProperty: true }) && box.right > 0 && !rail.inert,
    right: box.right,
    said: button.getAttribute('aria-expanded'),
    onButton: document.activeElement === button,
    background: document.querySelector('#_y-main').inert,
  };
});
const stored = async (page) => (await page.context().cookies()).find(({ name }) => name === 'yomihon_rail')?.value;
const words = (page) => page.evaluate(() => {
  const { left, top } = document.querySelector('.y-prose p').getBoundingClientRect();
  return { left, top };
});

try {
  // Beside the text: folded at first, opened by the button and by the key,
  // never moving or covering the words, and as the reader left it next time.
  let page = await visit(`${LONG}02.md`, { width: 1321 });
  assert.equal((await state(page)).shown, false);
  const text = await words(page);
  await page.click('[data-nav-toggle]');
  let now = await state(page);
  assert.ok(now.shown && now.said === 'true' && now.right <= text.left, JSON.stringify(now));
  assert.deepEqual(await words(page), text);
  await page.reload();
  assert.equal((await state(page)).shown, true);
  await page.locator('#_y-nav-rail a.ui-navitem').nth(3).focus();
  await page.keyboard.press('[');
  now = await state(page);
  assert.ok(!now.shown && now.said === 'false' && now.onButton, `folded with the focus in it: ${JSON.stringify(now)}`);
  await page.reload();
  assert.equal((await state(page)).shown, false);
  assert.equal(await stored(page), 'collapsed');

  // Narrower it is a drawer over a page that waits, and opening that is no
  // choice about the column. Crossing the width leaves nothing behind.
  await page.setViewportSize({ width: 1320, height: 800 });
  await page.waitForTimeout(200);
  await page.keyboard.press('[');
  now = await state(page);
  assert.ok(now.shown && now.background && now.said === 'true', JSON.stringify(now));
  assert.equal(await stored(page), 'collapsed');
  await page.setViewportSize({ width: 1440, height: 800 });
  await page.waitForTimeout(200);
  now = await state(page);
  assert.ok(!now.shown && !now.background && now.said === 'false', JSON.stringify(now));
  await page.keyboard.press('/');
  assert.equal((await state(page)).shown, true);
  assert.equal(await page.evaluate(() => document.activeElement.matches('[data-nav-filter]')), true, '/ does not reach the filter');

  // The filter narrows as the reader types, stays through the next page, and
  // Escape clears it; Enter opens the first row left.
  const rows = () => page.locator('#_y-nav-rail a.ui-navitem[href*="/long-rail/"]:visible').allTextContents();
  const all = (await rows()).length;
  await page.keyboard.type(' RAIL lesson 2');
  const narrowed = await rows();
  assert.ok(narrowed.length > 1 && narrowed.length < all && narrowed.every((row) => row.includes('Rail lesson 2')), narrowed.join());
  await page.keyboard.press('Enter');
  await page.waitForURL(`${BASE}${LONG}20.md`);
  assert.deepEqual(await rows(), narrowed);
  await page.locator(FILTER).fill('no such lesson');
  assert.deepEqual(await rows(), []);
  assert.equal(await page.locator('[data-filter-empty]').isVisible(), true);
  await page.keyboard.press('Escape');
  assert.equal((await rows()).length, all);
  await page.reload();
  assert.equal(await page.locator(FILTER).inputValue(), '');
  await page.context().close();

  // The row of the note being read is in view, with or without a script, and
  // the column then stays where the reader put it.
  const placed = (at) => at.evaluate(() => {
    const rail = document.querySelector('#_y-nav-rail');
    const row = rail.querySelector('.ui-navitem[aria-current="page"]').getBoundingClientRect();
    return { top: rail.scrollTop, inView: row.top >= rail.querySelector('.y-railhead').getBoundingClientRect().top && row.bottom <= innerHeight, page: scrollY };
  });
  for (const javaScriptEnabled of [true, false]) {
    page = await visit(`${LONG}30.md`, { rail: 'open', javaScriptEnabled });
    const at = await placed(page);
    assert.ok(at.top > 100 && at.inView && at.page === 0, `with script ${javaScriptEnabled}: ${JSON.stringify(at)}`);
    if (!javaScriptEnabled) await page.context().close();
    else {
      await page.evaluate(() => { document.querySelector('#_y-nav-rail').scrollTop = 200; });
      const href = await page.evaluate(() => [...document.querySelectorAll('#_y-nav-rail a.ui-navitem[href*="/long-rail/"]')].find((row) => row.getBoundingClientRect().top > 400).getAttribute('href'));
      // The browser can adjust its scroll anchor when a late web font
      // replaces the fallback, after the rail has restored its own place.
      const fonts = Promise.withResolvers();
      await page.route('**/fonts/*', async (route) => {
        await fonts.promise;
        await route.continue();
      });
      try {
        await page.goto(BASE + href, { waitUntil: 'domcontentloaded' });
        await frames(page);
        assert.equal((await placed(page)).top, 200);
      } finally {
        fonts.resolve();
      }
      await page.waitForLoadState();
      await page.evaluate(() => document.fonts.ready);
      assert.equal((await placed(page)).top, 200);
      // Going back up by key, no row is reached under the head that stays put.
      await page.locator('#_y-nav-rail a[href]:visible').last().focus();
      for (let step = 0; step < 25; step += 1) {
        await page.keyboard.press('Shift+Tab');
        const hidden = await page.evaluate(() => {
          const row = document.activeElement;
          return row.closest('#_y-nav-rail') && !row.closest('.y-railhead') && row.getBoundingClientRect().top < document.querySelector('.y-railhead').getBoundingClientRect().bottom - 1 ? row.textContent : '';
        });
        assert.equal(hidden, '', `step ${step + 1} focused a row under the head`);
      }
      await page.context().close();
    }
  }

  // A branch opened or closed by hand stays so, except over the note being read.
  page = await visit('/notes/Course/C02.md', { rail: 'open' });
  const side = page.locator('#_y-nav-rail details[data-key]').filter({ has: page.locator(':scope > summary', { hasText: '支線' }) });
  const chain = page.locator('#_y-nav-rail details[data-chain]').first();
  const before = await side.evaluate((details) => details.open);
  await side.locator(':scope > summary').click();
  await chain.locator(':scope > summary').click();
  await page.waitForTimeout(100);
  await page.goto(`${BASE}/notes/Course/C03.md`);
  assert.equal(await side.evaluate((details) => details.open), !before);
  assert.equal(await chain.evaluate((details) => details.open), true);
  await page.context().close();

  // Where the browser keeps nothing for the page, the column works all the same.
  const context = await browser.newContext({ viewport: { width: 1440, height: 800 } });
  await context.addCookies([{ name: 'yomihon_rail', value: 'open', url: BASE }]);
  await context.addInitScript(() => Object.defineProperty(window, 'sessionStorage', { get() { throw new DOMException('refused', 'SecurityError'); } }));
  page = await context.newPage();
  const errors = [];
  page.on('pageerror', (error) => errors.push(error.message));
  await page.goto(`${BASE}${LONG}02.md`);
  await page.locator(FILTER).fill('lesson 30');
  assert.equal((await rows()).length, 1);
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
console.log('PASS rail');
