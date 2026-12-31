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
// An in-page link must release the modal drawer even on a second
// visit to the same fragment, when there is no hashchange.
const narrow = await open(NOTE, { width: 640, height: 400 });
for (let visit = 0; visit < 2; visit++) {
  await narrow.locator('[data-nav-toggle]').click();
  const link = narrow.locator('#_y-nav-rail .y-toc__list a').nth(1);
  await link.press('Enter');
  const target = decodeURIComponent((await link.getAttribute('href')).slice(1));
  assert.equal(await narrow.locator('main').evaluate((main) => main.inert), false);
  assert.equal(await narrow.evaluate(() => document.activeElement.id), target);
}
await done('contents');
