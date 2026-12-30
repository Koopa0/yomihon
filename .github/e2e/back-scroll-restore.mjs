// Back puts the reader where they left a long note, whichever of the browser's
// caches it comes from, though code blocks and diagrams change its height after
// the first layout. The walk to the reading choices and back does too.
import assert from 'node:assert/strict';

import { chromium } from 'playwright-core';

import { arrived } from './support/arrival.mjs';
import { baseUrl, browser, done, open, visit } from './support/open.mjs';

const NOTE = '/notes/Notes/Back%20restore.md';
const drawn = (page) => page.waitForFunction(() => {
  const blocks = [...document.querySelectorAll('.mermaid-diagram')];
  return blocks.length > 0 && blocks.every((block) => block.querySelector('svg'));
});

const reviving = await chromium.launch({ channel: 'chrome', headless: true, ignoreDefaultArgs: ['--disable-back-forward-cache'] });
for (const [chrome, persisted] of [[browser, false], [reviving, true]]) {
  for (const width of [390, 1280]) {
    // Below the first and below the last block, each in a context that has
    // read nothing yet.
    for (const which of [0, -1]) {
      const context = await chrome.newContext({ viewport: { width, height: 800 } });
      const page = await context.newPage();
      await page.addInitScript(() => {
        window.positions = [];
        const note = () => { if (scrollY > 0) window.positions.push(Math.round(scrollY)); };
        addEventListener('scroll', note);
        addEventListener('pageshow', (event) => { window.persisted = event.persisted; });
      });
      await visit(page, NOTE);
      await drawn(page);
      const left = await page.locator('.y-prose pre, .y-prose .mermaid-diagram').evaluateAll((all, at) => {
        scrollTo(0, all.at(at).getBoundingClientRect().bottom + scrollY + 40);
        return Math.round(scrollY);
      }, which);
      await page.waitForTimeout(250);
      await page.evaluate(() => { window.persisted = null; window.positions = []; });
      await page.goto(`${baseUrl}/health`);
      await page.goBack({ waitUntil: 'commit' });
      await page.waitForFunction(() => window.persisted != null);
      await drawn(page);
      await page.waitForTimeout(300);
      const back = await page.evaluate(() => ({ persisted: window.persisted, seen: [...window.positions, Math.round(scrollY)] }));
      assert.equal(back.persisted, persisted, 'the note came from the other cache');
      assert.ok(back.seen.every((y) => Math.abs(y - left) <= 2), `at ${width}px the reader left at ${left} and Back showed ${back.seen}`);
      await context.close();
    }
  }
}
await reviving.close();

const page = await open('/notes/Notes/Glass%20Tide.md', { width: 390, cookies: { position: 'off' } });
const left = await page.evaluate(() => { scrollTo(0, 1200); return Math.round(scrollY); });
for (const change of [false, true]) {
  await page.locator('.y-prefslink:visible').first().click();
  await page.waitForURL('**/preferences?**');
  await arrived(page);
  if (change) await page.locator('form[action="/preferences"] label:has(input[name="lang"]:not(:checked))').first().click();
  if (change) await page.waitForFunction(() => document.documentElement.lang === 'en');
  await page.locator('.y-prefs__return').click();
  await page.waitForURL('**/notes/Notes/Glass%20Tide.md');
  await arrived(page);
  await page.waitForFunction((y) => Math.abs(scrollY - y) <= 2, left, { timeout: 3000 })
    .catch(async () => assert.fail(`back from the reading choices the window is at ${await page.evaluate(() => scrollY)}, want ${left}`));
}
await done('back-scroll-restore');
