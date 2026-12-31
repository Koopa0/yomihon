// Reading with the keyboard: the first stop skips to the text, and every stop
// after it can be seen, which the header, the marks beside the sections and the
// folded left column could each hide.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { arrived } from './support/arrival.mjs';
import { baseUrl as BASE } from './support/base.mjs';

const browser = await chromium.launch({ channel: 'chrome', headless: true });
try {
  for (const width of [1440, 390]) {
    const page = await browser.newPage({ viewport: { width, height: 800 }, reducedMotion: 'reduce' });
    await page.goto(`${BASE}/notes/Notes/Reading%20flow.md`);
    await arrived(page);
    const seen = () => page.evaluate(() => {
      const element = document.activeElement;
      if (element === document.body) return null;
      const box = element.getBoundingClientRect();
      const [left, right] = [Math.max(box.left, 0), Math.min(box.right, innerWidth)];
      const [top, bottom] = [Math.max(box.top, 0), Math.min(box.bottom, innerHeight)];
      const spots = [0.5, 0.1, 0.9].flatMap((x) => [0.5, 0.1, 0.9].map((y) => document.elementFromPoint(left + (right - left) * x, top + (bottom - top) * y)));
      return {
        name: element.outerHTML.slice(0, 120),
        text: Boolean(element.closest('main')),
        shown: right > left && bottom > top && element.checkVisibility({ visibilityProperty: true, opacityProperty: true }),
        onTop: spots.some((spot) => spot && (element.contains(spot) || spot.contains(element) || spot.closest('label')?.control === element)),
      };
    });

    await page.keyboard.press('Tab');
    const skip = await seen();
    assert.ok(skip.shown && skip.onTop, `the first stop is hidden: ${skip.name}`);
    await page.keyboard.press('Enter');
    assert.equal(await page.evaluate(() => document.activeElement.tagName), 'MAIN');

    let stops = 0;
    let last = null;
    for (let step = 0; step < 200; step += 1) {
      await page.keyboard.press('Tab');
      const stop = await seen();
      if (!stop || (stops > 0 && !stop.text)) break;
      assert.ok(stop.shown && stop.onTop, `at ${width}px the keyboard is on something hidden: ${stop.name}`);
      last = stop;
      stops += 1;
    }
    assert.ok(stops > 8, `only ${stops} stops in the note, the last ${last?.name}`);
    await page.close();
  }
} finally {
  await browser.close();
}
console.log('PASS tab-order');
