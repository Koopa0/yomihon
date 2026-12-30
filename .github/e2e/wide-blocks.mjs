// Code and tables too wide for the column of text may stand wider than it, but
// never over the notes beside a section, never under the left column, and never
// so far that the page scrolls sideways.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { arrived } from './support/arrival.mjs';
import { baseUrl as BASE } from './support/base.mjs';

const browser = await chromium.launch({ channel: 'chrome', headless: true });
try {
  for (const size of ['m', 'xl']) {
    for (const rail of ['collapsed', 'open']) {
      const context = await browser.newContext({ reducedMotion: 'reduce' });
      await context.addCookies([['rail', rail], ['textsize', size]].map(([name, value]) => ({ name: `yomihon_${name}`, value, url: BASE })));
      const page = await context.newPage();
      let widened = 0;
      for (const path of ['wide-code.md', 'wide-code-latin.md', 'tables-plates.md']) {
        await page.goto(`${BASE}/notes/Notes/${path}`);
        await arrived(page);
        for (const width of [390, 1024, 1121, 1321, 1440, 1759, 1761, 1920, 2560]) {
          await page.setViewportSize({ width, height: 900 });
          await page.waitForTimeout(150);
          const seen = await page.evaluate(() => {
            const box = (element) => element.getBoundingClientRect();
            const blocks = [...document.querySelectorAll('.y-main .y-prose :is(.y-code, .y-tablewrap)')];
            const column = document.querySelector('#_y-nav-rail');
            const beside = [...document.querySelectorAll('.y-margin > *')];
            if (column && !column.inert && column.checkVisibility({ visibilityProperty: true })) beside.push(column);
            const covered = blocks.flatMap((block) => beside.filter((other) => {
              const [a, b] = [box(block), box(other)];
              return b.width > 0 && b.height > 0 && a.left < b.right - 1 && a.right > b.left + 1 && a.top < b.bottom - 1 && a.bottom > b.top + 1;
            }).map((other) => `${block.textContent.trim().slice(0, 30)} and ${other.className}`));
            window.scrollBy(500, 0);
            return {
              covered,
              sideways: window.scrollX,
              wider: blocks.filter((block) => box(block).width > box(document.querySelector('.y-prose')).width + 1).length,
            };
          });
          widened += seen.wider;
          assert.deepEqual([seen.covered, seen.sideways], [[], 0], `${path} at ${width}px, text ${size}, left column ${rail}`);
        }
      }
      assert.ok(widened > 0, 'no block was drawn wider than the text, so nothing was tried');
      await context.close();
    }
  }

  // A 640px figure on its mat is wider than the text, and the longer sentence
  // under it wraps to that width.
  const page = await browser.newPage({ viewport: { width: 1920, height: 900 } });
  await page.goto(`${BASE}/notes/Notes/figure-hover.md`);
  assert.equal(await page.locator('.y-prose .figure-embed').evaluate((figure) => figure.offsetWidth), 640 + 2 * 28);
} finally {
  await browser.close();
}
console.log('PASS wide-blocks');
