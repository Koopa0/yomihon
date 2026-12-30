// The settings page keeps a choice in the browser the moment it is picked, and
// every page the reader meets afterwards agrees with what was kept.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { baseUrl as BASE } from './support/base.mjs';

const NOTE = '/notes/Writing/lessons/japanese/L01.md';
const SETTINGS = `/preferences?from=${encodeURIComponent(NOTE)}`;
const CHOSEN = { theme: 'light', paper: 'washi', textsize: 'xl', font: 'sans', ruby: 'off', shortcuts: 'off', sectionbuttons: 'always' };
const DEFAULTS = { theme: 'system', paper: 'stone', textsize: 'm', font: 'serif', ruby: 'on', shortcuts: 'on', sectionbuttons: 'hover' };

const pick = (page, field, value) => page.click(`[data-pref-field="${field}"] input[value="${value}"]`);

// The root attributes the stylesheet reads, by the name of the choice.
const root = (page) => page.evaluate(() => {
  const { theme, paper, textsize, font, ruby, singleKeyShortcuts: shortcuts, sectionbuttons } = document.documentElement.dataset;
  return { theme, paper, textsize, font, ruby, shortcuts, sectionbuttons };
});
const shown = (page) => page.evaluate((names) => Object.fromEntries(
  names.map((name) => [name, document.querySelector(`[data-pref-field="${name}"] input:checked`)?.value]),
), Object.keys(CHOSEN));
const stored = async (context) => Object.fromEntries((await context.cookies()).map(({ name, value }) => [name.replace('yomihon_', ''), value]));

const browser = await chromium.launch({ channel: 'chrome', headless: true });
try {
  // Picked, kept, and shown at once on the page and its sample, with nothing sent.
  const context = await browser.newContext({ viewport: { width: 1280, height: 900 } });
  const page = await context.newPage();
  await page.goto(BASE + SETTINGS);
  assert.deepEqual(await shown(page), DEFAULTS);
  const sent = [];
  page.on('request', (request) => sent.push(request.url()));
  const sample = () => page.evaluate(() => getComputedStyle(document.querySelector('.y-prefs__sheet .y-prose p')).fontSize);
  const before = await sample();
  for (const [field, value] of Object.entries(CHOSEN)) await pick(page, field, value);
  assert.deepEqual(await root(page), CHOSEN);
  assert.notEqual(await sample(), before, 'the sample did not take the size');
  const cookies = await stored(context);
  for (const [field, value] of Object.entries(CHOSEN)) assert.equal(cookies[field], value, `the ${field} kept`);
  assert.deepEqual(sent.filter((url) => new URL(url).pathname === '/preferences'), []);

  // The note, the settings page again, and a page the browser revives from its
  // cache with an older look all follow the cookies.
  await page.click('.y-prefs__return');
  await page.waitForURL(BASE + NOTE);
  assert.deepEqual(await root(page), CHOSEN);
  await page.goto(BASE + SETTINGS);
  assert.deepEqual(await shown(page), CHOSEN);
  const revive = () => page.evaluate(() => window.dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })));
  const setCookies = (choices) => context.addCookies(Object.entries(choices).map(([name, value]) => ({ name: `yomihon_${name}`, value, url: BASE })));
  const later = { theme: 'dark', paper: 'white', textsize: 'l', font: 'kai', ruby: 'on', shortcuts: 'on', sectionbuttons: 'hover' };
  await setCookies(later);
  await revive();
  assert.deepEqual(await root(page), later);
  assert.deepEqual(await shown(page), later);
  await page.goto(BASE + NOTE);
  await setCookies({ ruby: 'off' });
  await revive();
  assert.equal(await page.getAttribute('[data-ruby-toggle]', 'aria-pressed'), 'false');
  // A value the server would not honour is no choice.
  await setCookies({ paper: 'parchment', textsize: 'huge', ruby: 'maybe', shortcuts: 'no', sectionbuttons: 'sometimes' });
  await revive();
  assert.deepEqual(await root(page), { ...DEFAULTS, theme: 'dark', font: 'kai' });
  await context.close();

  // A browser that will not keep the choice puts it back and says so, until one
  // is kept.
  const refusing = await browser.newPage();
  await refusing.addInitScript(() => {
    const own = Object.getOwnPropertyDescriptor(Document.prototype, 'cookie');
    window.refuse = true;
    Object.defineProperty(document, 'cookie', { get: () => own.get.call(document), set: (value) => { if (!window.refuse) own.set.call(document, value); } });
  });
  await refusing.goto(BASE + SETTINGS);
  const status = refusing.locator('[data-pref-field="theme"] [data-pref-status]');
  await pick(refusing, 'theme', 'dark');
  assert.equal((await shown(refusing)).theme, 'system');
  assert.equal((await root(refusing)).theme, undefined);
  assert.notEqual(await status.textContent(), '', 'the refusal is not said');
  await refusing.evaluate(() => { window.refuse = false; });
  await pick(refusing, 'theme', 'dark');
  assert.equal(await status.textContent(), '');
  await refusing.close();

  // The browser fetches the next page ahead, and a theme chosen after that is
  // not undone by the copy it holds.
  for (const choose of [false, true]) {
    const reading = await browser.newContext();
    const note = await reading.newPage();
    const cdp = await reading.newCDPSession(note);
    const ready = new Promise((resolve) => {
      cdp.on('Preload.prefetchStatusUpdated', ({ status: at }) => at === 'Ready' && resolve());
    });
    await cdp.send('Preload.enable');
    await note.goto(BASE + NOTE);
    await Promise.race([ready, note.waitForTimeout(5000)]);
    if (choose) {
      const settings = await reading.newPage();
      await settings.goto(BASE + SETTINGS);
      await pick(settings, 'theme', 'dark');
      await settings.close();
      await note.waitForTimeout(300);
    }
    await note.locator('a[rel="next"]').first().click();
    await note.waitForURL((url) => url.href !== BASE + NOTE);
    const arrival = await note.evaluate(() => ({ theme: document.documentElement.dataset.theme, delivery: performance.getEntriesByType('navigation')[0].deliveryType }));
    if (choose) assert.equal(arrival.theme, 'dark', 'the next page undid the theme');
    else assert.equal(arrival.delivery, 'navigational-prefetch');
    await reading.close();
  }
} finally {
  await browser.close();
}
console.log('PASS preferences');
