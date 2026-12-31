// No page scrolls sideways in a 320px window, or at 200% text in a wide one, not
// even where the words hold a run the browser cannot break; and that run is
// still shown whole.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { arrived } from './support/arrival.mjs';
import { baseUrl as BASE } from './support/base.mjs';

const PAGES = [
  '/', '/notes/Notes/browser-boundary.md', '/notes/Notes/reading-fidelity.md', '/notes/Notes/prose-type.md', '/notes/Notes/Reading%20flow.md',
  '/notes/Writing/lessons/japanese/L01.md', '/notes/Examples/code-copy.go', '/search?q=stoppedAt', `/search?q=${'unbreakable'.repeat(12)}`,
  '/courses', '/courses/Maps/branches.md', '/listen/Maps/listen.md',
  '/reports', '/marks', '/journal?month=2026-07', '/health', '/preferences',
  '/compare/Notes/cutover.md?with=Notes%2Fcutover-zh-tw.md',
];

const browser = await chromium.launch({ channel: 'chrome', headless: true });
try {
  for (const [viewport, zoom] of [[{ width: 320, height: 640 }, ''], [{ width: 1280, height: 800 }, '200%']]) {
    const page = await browser.newPage({ viewport, reducedMotion: 'reduce' });
    const wider = () => page.evaluate(() => {
      window.scrollBy(500, 0);
      return window.scrollX;
    });
    for (const path of PAGES) {
      const response = await page.goto(BASE + path);
      assert.equal(response.status(), 200, path);
      await arrived(page);
      await page.evaluate((size) => { document.documentElement.style.fontSize = size; }, zoom);
      assert.equal(await wider(), 0, `${path} scrolls sideways at ${viewport.width}px ${zoom}`);
    }

    // Every line of a paragraph with a long run ends inside the column.
    for (const [path, block] of [['/notes/Notes/browser-boundary.md', '.y-prose p'], ['/search?q=stoppedAt', '.y-found__item *']]) {
      await page.goto(BASE + path);
      await page.evaluate((size) => { document.documentElement.style.fontSize = size; }, zoom);
      const cut = await page.locator(block).evaluateAll((all) => {
        const long = all.filter((element) => /[^\s\u3000-\u9fff]{40,}/.test(element.textContent) && !element.closest('.y-sr'));
        return { long: long.length, cut: long.filter((element) => {
          const range = document.createRange();
          range.selectNodeContents(element);
          const inside = element.closest('.y-prose, main').getBoundingClientRect();
          return [...range.getClientRects()].some((line) => line.right > inside.right + 1 || line.left < inside.left - 1);
        }).map((element) => element.textContent.trim().slice(0, 80)) };
      });
      assert.ok(cut.long > 0, `${path} has no run too long for the window`);
      assert.deepEqual(cut.cut, [], path);
    }

    // Neither does the drawer.
    await page.goto(`${BASE}/notes/Notes/alpha.md`);
    await arrived(page);
    await page.evaluate((size) => { document.documentElement.style.fontSize = size; }, zoom);
    if (viewport.width === 320) await page.locator('[data-nav-toggle]:visible').click();
    const scrollers = await page.evaluate(() => [...document.querySelectorAll('#_y-nav-rail, #_y-nav-rail *')].filter((element) => {
      const { overflowX } = getComputedStyle(element);
      return ['auto', 'scroll'].includes(overflowX) && element.scrollWidth > element.clientWidth;
    }).map((element) => element.outerHTML.slice(0, 100)));
    assert.deepEqual(scrollers, []);
    await page.close();
  }
} finally {
  await browser.close();
}
console.log('PASS phone-width');
