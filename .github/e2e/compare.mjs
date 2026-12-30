// Two notes side by side: each column scrolls on its own until the reader
// levels them, marks its own place in its own contents, and on a phone the
// other note is one press away.
import assert from 'node:assert/strict';

import { done, open } from './support/open.mjs';

const PAGE = '/compare/Notes/cutover.md?with=Notes%2Fcutover-zh-tw.md';
const page = await open(PAGE, { height: 440 });
const tops = () => page.evaluate(() => ['compare-a', 'compare-b'].map((id) => Math.round(document.getElementById(id).scrollTop)));
const toLastHeading = () => page.evaluate(() => {
  const a = document.getElementById('compare-a');
  document.getElementById('compare-b').scrollTop = 0;
  a.scrollTop += [...a.querySelectorAll('.y-prose [data-level]')].at(-1).getBoundingClientRect().top - 72;
});

const boxes = await page.locator('.y-compare__column').evaluateAll((all) => all.map((column) => column.getBoundingClientRect()).map(({ left, right, top }) => ({ left, right, top })));
assert.ok(boxes[0].right <= boxes[1].left + 1 && boxes[0].top === boxes[1].top, `the columns are not side by side: ${JSON.stringify(boxes)}`);

await toLastHeading();
let [a, b] = await tops();
assert.ok(a > 100 && b === 0, `moving one column alone left them at ${a} and ${b}`);
await page.evaluate(() => { document.getElementById('compare-b').scrollTop = 1e6; });
await page.waitForTimeout(200);
const marked = await page.locator('[data-note-column]').evaluateAll((columns) => columns.map((column) => [...column.querySelectorAll('.y-toc__list a[aria-current="location"]')]
  .map((link) => document.getElementById(decodeURIComponent(link.getAttribute('href').slice(1)))?.closest('[data-note-column]') === column)));
assert.deepEqual(marked, [[true], [true]], 'each contents list marks one heading, of its own note');
await toLastHeading();

const align = page.locator('[data-compare-align]');
await align.click();
assert.equal(await align.getAttribute('aria-pressed'), 'true');
[a, b] = await tops();
assert.ok(b > 0, 'levelling left the second note at its top');
await align.click();
await toLastHeading();
assert.equal((await tops())[1], 0, 'the columns still move together after levelling is let go');

const phone = await open(PAGE, { width: 390 });
assert.ok(await phone.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'the comparison scrolls sideways on a phone');
await phone.locator('.y-compare__tabs a').nth(1).focus();
await phone.keyboard.press('Enter');
await phone.waitForFunction(() => {
  const under = Math.max(document.querySelector('.y-compare__tabs').getBoundingClientRect().bottom, document.querySelector('.y-header').getBoundingClientRect().bottom);
  const top = document.querySelector('#compare-b .y-title').getBoundingClientRect().top;
  return top >= under - 1 && top < innerHeight / 2;
}, null, { timeout: 2000 }).catch(() => assert.fail('the tab does not bring the second note under the strip of tabs'));
await done('compare');
