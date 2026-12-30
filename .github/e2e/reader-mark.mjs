// A bookmark is a heading and a distance below it, so it is followed back to the
// same words in a window of another width, and to the top when the heading is gone.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { arrived } from './support/arrival.mjs';
import { baseUrl as BASE } from './support/base.mjs';
import { frames, scrollTop, settled } from './support/position.mjs';

const NOTE = '/notes/Notes/Reading%20flow.md';

const browser = await chromium.launch({ channel: 'chrome', headless: true });
const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
try {
  // The place this browser keeps of its own accord would hide a wrong landing.
  await context.addCookies([{ name: 'yomihon_position', value: 'off', url: BASE }]);
  const page = await context.newPage();
  const open = async (path) => {
    await page.goto(BASE + path);
    await arrived(page);
    await settled(page);
  };
  await open(NOTE);
  await page.evaluate(() => window.scrollTo(0, 1250));
  await page.locator('[data-mark-button]:visible').click();
  await page.locator('[data-mark-said]:visible').first().waitFor();
  assert.equal(await scrollTop(page), 1250);

  await page.setViewportSize({ width: 390, height: 844 });
  await open('/');
  const link = page.locator('[data-home-continue] [data-continue-link]');
  const kept = new URL(await link.getAttribute('href'), BASE);
  const below = Number(kept.searchParams.get('at'));
  assert.ok(below > 20 && kept.hash);
  await link.click();
  await page.waitForURL(`${BASE}${NOTE}*`);
  await arrived(page);
  await settled(page);
  const want = await page.evaluate((id) => document.getElementById(id).getBoundingClientRect().top + window.scrollY, decodeURIComponent(kept.hash.slice(1))) + below;
  const at = await scrollTop(page);
  assert.ok(Math.abs(at - want) <= 4, `the bookmark is at ${want} on a phone and the note opened at ${at}`);
  assert.equal(new URL(page.url()).searchParams.has('at'), false);

  await open(`${NOTE}?at=900#a-heading-that-is-gone`);
  await frames(page);
  assert.equal(await scrollTop(page), 0);
} finally {
  await context.request.delete(`${BASE}/bookmark`);
  await browser.close();
}
console.log('PASS reader-mark');
