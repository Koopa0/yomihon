// On a phone a drawing wider than the column scrolls inside its own mat, by
// touch and by keyboard, and the page does not scroll sideways for it. No
// picture is drawn out of its proportions.
import assert from 'node:assert/strict';

import { done, open } from './support/open.mjs';

const mats = (page) => page.locator('.y-article .mat').evaluateAll((all) => all.map((mat) => ({
  over: mat.scrollWidth - mat.clientWidth,
  stop: mat.tabIndex,
  role: mat.getAttribute('role'),
  name: mat.getAttribute('aria-label') ?? '',
})));

const page = await open('/notes/Notes/figure-mat.md', { width: 375, height: 800 });
await page.waitForFunction(() => [...document.querySelectorAll('.mat')].some((mat) => mat.tabIndex === 0));
const phone = await mats(page);
assert.ok(phone.some((mat) => mat.over > 0) && phone.some((mat) => mat.over <= 0), `want a mat that scrolls and one that does not: ${JSON.stringify(phone)}`);
for (const mat of phone) {
  if (mat.over > 0) assert.ok(mat.stop === 0 && mat.role && mat.name, `a mat that scrolls is not a named stop: ${JSON.stringify(mat)}`);
  else assert.ok(mat.stop < 0 && !mat.role, `a mat with nothing to scroll is a stop: ${JSON.stringify(mat)}`);
}
assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth), 'the page scrolls sideways');
const stretched = await page.locator('.y-article .y-prose img').evaluateAll((all) => all.map((img) => ({ src: img.src, drawn: img.clientWidth / img.clientHeight, own: img.naturalWidth / img.naturalHeight })).filter((img) => !(Math.abs(img.drawn / img.own - 1) < 0.03)));
assert.deepEqual(stretched, []);
const wide = page.locator('.mat[tabindex="0"]').first();
await wide.focus();
await page.keyboard.press('ArrowRight');
await page.waitForFunction(() => document.activeElement.scrollLeft > 0, null, { timeout: 2000 });

await page.setViewportSize({ width: 1280, height: 800 });
await page.waitForFunction(() => [...document.querySelectorAll('.mat')].every((mat) => mat.tabIndex < 0 || mat.scrollWidth > mat.clientWidth), null, { timeout: 2000 });
await done('figure-mat');
