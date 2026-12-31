// Searching: the results page answers in place and its address stays true, the
// header's field drops its answer under itself, and a phone's glass opens the
// same search over the screen. However it is left, the reader is back where
// they were.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { arrived } from './support/arrival.mjs';
import { baseUrl as BASE } from './support/base.mjs';

const NOTE = '/notes/Notes/alpha.md';

const browser = await chromium.launch({ channel: 'chrome', headless: true });
const open = async (width, path) => {
  const page = await (await browser.newContext({ viewport: { width, height: 844 }, reducedMotion: 'reduce' })).newPage();
  await page.goto(BASE + path);
  await arrived(page);
  return page;
};
const hrefs = (rows) => rows.evaluateAll((all) => all.map((row) => row.getAttribute('href')));

try {
  // The results page.
  const results = await open(390, '/search?q=alpha');
  const found = results.locator('.y-found__item');
  const field = results.locator('.y-searchpage__form [data-live-search-input]');
  const forAlpha = await hrefs(found);
  assert.ok(forAlpha.length > 0);
  await results.evaluate(() => { window.stayed = true; });
  const entries = await results.evaluate(() => history.length);
  await field.fill('beta');
  await results.waitForURL('**/search?q=beta');
  const forBeta = await hrefs(found);
  assert.notDeepEqual(forBeta, forAlpha);
  assert.deepEqual(await results.evaluate(() => [window.stayed, history.length]), [true, entries]);
  await results.reload();
  assert.deepEqual(await hrefs(found), forBeta);

  // An order chosen by the keyboard leaves the keyboard on it.
  await results.locator('[data-search-choice]:not([aria-current])').first().focus();
  await results.keyboard.press('Enter');
  await results.waitForURL('**&sort=recent');
  assert.equal(await results.evaluate(() => document.activeElement.matches('[data-search-choice][aria-current]')), true);
  await results.goto(`${BASE}/search?q=beta`);
  await arrived(results);

  // A slow answer to an older query does not replace a newer one's.
  await results.route('**/search/results?*', async (route) => {
    if (new URL(route.request().url()).searchParams.get('q') === 'alpha') await new Promise((resolve) => { setTimeout(resolve, 900); });
    await route.continue().catch(() => {});
  });
  await field.fill('alpha');
  await results.waitForTimeout(400);
  await field.fill('beta');
  await results.waitForTimeout(1500);
  assert.deepEqual(await hrefs(found), forBeta);
  assert.equal(new URL(results.url()).searchParams.get('q'), 'beta');

  // A search that was made is offered again.
  await field.press('Enter');
  await results.goto(`${BASE}/search`);
  await arrived(results);
  assert.ok((await results.locator('[data-recent-list] a').allTextContents()).some((words) => words.includes('beta')));

  // An input method's half-typed word asks nothing and Enter only accepts it.
  await results.unroute('**/search/results?*');
  const asked = [];
  results.on('request', (request) => { if (request.url().includes('/search/results')) asked.push(new URL(request.url()).searchParams.get('q')); });
  await field.focus();
  const input = await results.context().newCDPSession(results);
  await input.send('Input.imeSetComposition', { text: 'か', selectionStart: 1, selectionEnd: 1 });
  await results.waitForTimeout(400);
  assert.deepEqual(asked, []);
  await input.send('Input.insertText', { text: '仮名' });
  await results.waitForURL((url) => url.searchParams.get('q') === '仮名');
  assert.deepEqual(asked, ['仮名']);

  // The header's field on a wide window, opened from a link in the note.
  const wide = await open(1280, NOTE);
  const link = wide.locator('.y-prose a').first();
  const box = wide.locator('.y-searchfield [data-live-search-input]');
  const panel = wide.locator('.y-searchfield [data-live-search-panel]');
  const rows = panel.locator('[data-live-search-row]');
  const here = (locator) => locator.evaluate((element) => element === document.activeElement);
  await link.focus();
  await wide.keyboard.press('Control+k');
  assert.ok(await here(box));
  await wide.keyboard.type('alpha');
  await rows.nth(1).waitFor();
  const [under, over] = [await panel.boundingBox(), await box.boundingBox()];
  assert.ok(under.y >= over.y + over.height - 1 && under.x >= 0 && under.x + under.width <= 1280);
  await wide.keyboard.press('Escape');
  assert.ok(await panel.isHidden() && await here(box));
  await wide.keyboard.press('ArrowDown');
  await wide.keyboard.press('Tab');
  assert.ok(await here(rows.first()));
  await wide.keyboard.press('Escape');
  assert.ok(await panel.isHidden() && await here(box), 'the first Escape did more than put the answer away');
  await wide.keyboard.press('Escape');
  assert.ok(await here(link), 'the second Escape did not go back to the link the reader was on');
  await wide.keyboard.press('Control+k');
  await rows.nth(1).waitFor();
  await wide.keyboard.press('Control+k');
  assert.ok(await panel.isHidden() && await here(link));
  await wide.keyboard.press('Control+k');
  await rows.nth(1).waitFor();
  await wide.mouse.click(640, 700);
  assert.ok(await panel.isHidden(), 'a press on the page left the answer over it');

  // The arrows choose a row, and Enter opens it.
  await box.fill('beta');
  await wide.waitForResponse((response) => response.url().includes('/search/results') && response.url().includes('q=beta'));
  await wide.waitForFunction(() => document.querySelector('.y-searchfield [data-live-search-panel]').getAttribute('aria-busy') === 'false');
  const second = new URL(await rows.nth(1).getAttribute('href'), BASE);
  await box.press('ArrowDown');
  assert.ok(await here(box));
  assert.equal(await box.getAttribute('aria-activedescendant'), await rows.nth(1).getAttribute('id'));
  await box.press('Enter');
  await wide.waitForURL((url) => url.pathname === second.pathname);

  // With the list put away, Enter searches for the words.
  await arrived(wide);
  await box.fill('beta');
  await rows.nth(1).waitFor();
  await box.press('Escape');
  await box.press('Enter');
  await wide.waitForURL('**/search?q=beta');

  // A phone: the glass, and the keys of a keyboard joined to it.
  const phone = await open(390, NOTE);
  const dialog = phone.locator('dialog[data-search]');
  const glass = phone.locator('[data-search-open]');
  await glass.click();
  await dialog.waitFor();
  assert.ok(await here(dialog.locator('[data-live-search-input]')));
  await phone.keyboard.type('alpha');
  await dialog.locator('[data-live-search-row]').first().waitFor();
  const current = dialog.locator('[data-current]');
  const first = await current.getAttribute('id');
  const firstBackground = () => dialog.locator('[data-live-search-row]').first().evaluate((row) => getComputedStyle(row).backgroundColor);
  const selectedBackground = await firstBackground();
  await phone.keyboard.press('ArrowDown');
  assert.notEqual(await current.getAttribute('id'), first);
  assert.equal(await dialog.locator('input[type="search"]').getAttribute('aria-activedescendant'), await current.getAttribute('id'));
  assert.notEqual(await firstBackground(), selectedBackground, 'the keyboard selection must be visible in a narrow search');
  // Moving to a result with Tab must not leave a different row selected.
  const firstResult = dialog.locator('[data-live-search-row]').first();
  await firstResult.focus();
  assert.equal(await current.getAttribute('id'), first);
  await phone.keyboard.press('Tab');
  assert.ok(await here(current), 'focus and selection identify different links');
  await dialog.locator('[data-search-close]').click();
  await dialog.waitFor({ state: 'hidden' });
  assert.ok(await here(glass));
  await phone.locator('.y-prose a').first().focus();
  await phone.keyboard.press('Control+k');
  await dialog.waitFor();
  await phone.keyboard.press('Escape');
  await dialog.waitFor({ state: 'hidden' });
  assert.ok(await here(phone.locator('.y-prose a').first()));

  // A match on this very page must release the modal before text-fragment
  // navigation. A new document won't replace it for us.
  const samePage = dialog.locator('[data-live-search-row][href^="/notes/Notes/alpha.md"]').first();
  // A reader can reach a retained link before the queued toggle and the
  // refreshed results arrive. Neither should take the keyboard away.
  await samePage.evaluate(async (link) => {
    const opening = new Promise((resolve) => {
      link.closest('dialog').addEventListener('toggle', resolve, { once: true });
    });
    document.querySelector('[data-search-open]').click();
    link.focus();
    await opening;
  });
  await phone.waitForFunction(() => document.querySelector('dialog[data-search] [data-live-search-panel]').getAttribute('aria-busy') === 'false');
  assert.ok(await here(samePage), 'reopening search took focus away from the chosen result');
  await phone.keyboard.press('Enter');
  await dialog.waitFor({ state: 'hidden', timeout: 3000 });
  assert.equal(new URL(phone.url()).pathname, NOTE);

  // Without the script the glass still opens a search that answers.
  const plain = await (await browser.newContext({ viewport: { width: 390, height: 844 }, javaScriptEnabled: false })).newPage();
  await plain.goto(BASE + NOTE);
  await plain.locator('[data-search-open]').click();
  await plain.locator('dialog[data-search] [data-live-search-input]').fill('beta');
  await plain.keyboard.press('Enter');
  await plain.waitForURL('**/search?q=beta');
} finally {
  await browser.close();
}
console.log('PASS search');
