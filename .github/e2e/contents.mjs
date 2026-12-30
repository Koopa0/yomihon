// The contents beside a note mark the section being read as the window moves,
// and the space bar moves a note just opened without a Tab first.
import assert from 'node:assert/strict';

import { done, open } from './support/open.mjs';

const NOTE = '/notes/Notes/Glass%20Tide.md';
const page = await open(NOTE, { height: 700 });
const current = '.y-toc__list:not([data-running-contents]) a[aria-current="location"]';
const links = await page.locator('.y-toc__list:not([data-running-contents]) a').evaluateAll((all) => all.map((a) => a.getAttribute('href')));
assert.ok(links.length > 4);
const readAt = async (href) => {
  await page.evaluate((to) => {
    document.getElementById(decodeURIComponent(to.slice(1))).scrollIntoView({ behavior: 'instant' });
  }, href);
  await page.waitForFunction(([selector, want]) => document.querySelector(selector)?.getAttribute('href') === want, [current, href], { timeout: 2000 })
    .catch(async () => assert.fail(`with ${href} at the top the contents mark ${await page.locator(current).evaluateAll((all) => all.map((a) => a.getAttribute('href')))}`));
  assert.equal(await page.locator(current).count(), 1);
};
for (const href of [links[1], links[2], links[1]]) await readAt(href);

const fresh = await open(NOTE, { height: 700 });
await fresh.keyboard.press('Space');
await fresh.waitForFunction(() => scrollY > 0, null, { timeout: 2000 });
await done('contents');
