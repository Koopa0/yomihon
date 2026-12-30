// The single keys act on a page being read, and on nothing else: not under a
// modifier, not while the reader types, not behind an open window, and not once
// they are turned off. The keys with a modifier stay.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { arrived } from './support/arrival.mjs';
import { baseUrl as BASE } from './support/base.mjs';

const LESSON = '/notes/Writing/lessons/japanese/L01.md';

const browser = await chromium.launch({ channel: 'chrome', headless: true });
try {
  const page = await browser.newPage({ viewport: { width: 1000, height: 800 }, reducedMotion: 'reduce' });
  // The single keys a script on the page took for itself, in order.
  await page.addInitScript(() => {
    window.taken = [];
    window.addEventListener('keydown', (event) => queueMicrotask(() => {
      if (event.defaultPrevented) window.taken.push(event.key);
    }));
  });
  const open = async (path) => {
    await page.goto(BASE + path);
    await arrived(page);
  };
  const state = () => page.evaluate(() => ({
    drawer: document.documentElement.dataset.nav,
    ruby: document.documentElement.dataset.ruby,
    help: document.querySelector('#_y-kbd-help').matches(':popover-open'),
    search: document.activeElement.matches('.y-searchfield input'),
  }));
  const after = async (key) => {
    await page.keyboard.press(key);
    return state();
  };
  const SINGLE = ['/', '[', '?', 'r'];
  const actsOnNothing = async (keys, when) => {
    const before = await state();
    await page.evaluate(() => { window.taken = []; });
    for (const key of keys) assert.deepEqual(await after(key), before, `${key} ${when}`);
    assert.deepEqual(await page.evaluate(() => window.taken), [], when);
  };

  await open(LESSON);
  const rest = await state();
  assert.deepEqual(rest, { drawer: 'closed', ruby: 'on', help: false, search: false });
  assert.equal((await after('?')).help, true);
  assert.equal((await after('?')).help, false);
  assert.equal((await after('r')).ruby, 'off');
  assert.equal((await after('r')).ruby, 'on');
  assert.equal((await after('[')).drawer, 'open');
  // Escape that ends an input method's word is the input method's.
  await page.evaluate(() => document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true, isComposing: true })));
  assert.equal((await state()).drawer, 'open');
  assert.equal((await after('Escape')).drawer, 'closed');

  await actsOnNothing(['Control', 'Alt', 'Meta'].flatMap((held) => SINGLE.map((key) => `${held}+${key}`)), 'with a modifier held');

  await page.locator('[data-concept]').first().click();
  await page.locator('[data-concept-sheet][open]').waitFor();
  await actsOnNothing(SINGLE, 'behind an open window');
  await page.keyboard.press('Escape');

  const field = page.locator('.y-searchfield input[name="q"]');
  await field.focus();
  await actsOnNothing(SINGLE, 'typed into a field');
  assert.equal(await field.inputValue(), SINGLE.join(''));

  // With nothing on the page to filter, the filter's key goes to the search.
  await open('/preferences');
  assert.equal((await after('/')).search, true);

  const choose = async (value) => {
    await open('/preferences');
    await page.locator(`[data-pref-field="shortcuts"] [value="${value}"]`).check({ force: true });
  };
  await choose('off');
  await open(LESSON);
  await actsOnNothing(SINGLE, 'once turned off');
  assert.equal((await after('Control+k')).search, true);
  assert.equal((await after('Escape')).search, false);
  await choose('on');
  await open(LESSON);
  assert.equal((await after('?')).help, true);
} finally {
  await browser.close();
}
console.log('PASS shortcuts');
