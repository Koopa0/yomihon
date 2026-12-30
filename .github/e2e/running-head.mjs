// Inside a note's sections the header names the one being read, and a press on
// that name opens the note's contents in place.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { arrived } from './support/arrival.mjs';
import { baseUrl as BASE } from './support/base.mjs';
import { settled } from './support/position.mjs';

const browser = await chromium.launch({ channel: 'chrome', headless: true });
try {
  const page = await browser.newPage({ viewport: { width: 1512, height: 900 }, reducedMotion: 'reduce' });
  await page.goto(`${BASE}/notes/Notes/Back%20restore.md`);
  await arrived(page);
  await settled(page);
  const head = page.locator('[data-running-head]');
  const list = page.locator('[popover]:has([data-running-contents])');
  const named = (words) => page.waitForFunction((want) => {
    const button = document.querySelector('[data-running-head]');
    const shown = button.checkVisibility({ visibilityProperty: true, opacityProperty: true });
    return want === null ? !shown : shown && button.querySelector('[data-running-head-title]').textContent.trim() === want;
  }, words, { timeout: 2000 }).catch(() => assert.fail(`the header does not name ${words}`));
  const sections = await page.evaluate(() => [...document.querySelectorAll('.y-prose > [data-level="2"], .y-prose > .y-sect > [data-level="2"]')].map((heading) => ({ id: heading.id, words: heading.textContent.replace(/\s+/g, ' ').trim() })));
  assert.ok(sections.length > 3);
  const readAt = (id, above = 0) => page.evaluate(([to, px]) => {
    document.getElementById(to).scrollIntoView();
    window.scrollBy(0, -px);
  }, [id, above]);

  // Nothing over the note's head and introduction; each section in turn; nothing
  // again after a jump back up.
  await named(null);
  await readAt(sections[0].id, 40);
  await named(null);
  for (const { id, words } of sections.slice(0, 4)) {
    await readAt(id);
    await named(words);
  }
  await page.evaluate(() => window.scrollTo(0, 0));
  await named(null);

  await readAt(sections[2].id);
  await named(sections[2].words);
  await head.click();
  await list.waitFor();
  assert.equal(await head.getAttribute('aria-expanded'), 'true');
  const rows = await list.locator('a').evaluateAll((all) => all.map((row) => ({ id: decodeURIComponent(row.hash.slice(1)), words: row.querySelector('.y-contentspop__title').textContent.trim(), now: row.getAttribute('aria-current') })));
  assert.deepEqual(rows, sections.map((section, index) => ({ ...section, now: index === 2 ? 'location' : null })));
  await list.locator('a').nth(3).click();
  await list.waitFor({ state: 'hidden' });
  await named(sections[3].words);

  // Escape, or a press on nothing, gives the focus back to the name; a press on
  // a control leaves it there.
  const focused = () => page.evaluate(() => (document.activeElement.matches('[data-running-head]') ? 'name' : document.activeElement.tagName));
  const reopen = async () => {
    await head.focus();
    await page.keyboard.press('Enter');
    await list.waitFor();
    await page.keyboard.press('Tab');
  };
  await reopen();
  assert.equal(await list.evaluate((it) => it.contains(document.activeElement)), true);
  await page.keyboard.press('Escape');
  await list.waitFor({ state: 'hidden' });
  assert.equal(await focused(), 'name');
  await reopen();
  const field = page.locator('.y-searchfield [data-live-search-input]');
  const gap = await page.locator('.y-searchfield').boundingBox();
  await page.mouse.click(gap.x - 6, gap.y + gap.height / 2);
  await list.waitFor({ state: 'hidden' });
  assert.equal(await focused(), 'name');
  await reopen();
  await field.click();
  await list.waitFor({ state: 'hidden' });
  assert.equal(await focused(), 'INPUT');
  await field.press('Escape');

  // It never covers the header's own controls, at any width.
  for (const width of [1512, 1280, 1100, 960, 800, 640, 390]) {
    await page.setViewportSize({ width, height: 900 });
    await readAt(sections[2].id);
    await page.waitForTimeout(150);
    const covered = await page.evaluate(() => {
      const button = document.querySelector('[data-running-head]');
      if (!button.checkVisibility({ visibilityProperty: true })) return [];
      const name = button.getBoundingClientRect();
      return [...document.querySelectorAll('.y-header :is(a, button, input)')].filter((other) => {
        const box = other.getBoundingClientRect();
        return other !== button && !other.closest('[popover]') && other.checkVisibility({ visibilityProperty: true }) && box.width > 0 && box.left < name.right - 1 && box.right > name.left + 1;
      }).map((other) => other.outerHTML.slice(0, 80));
    });
    assert.deepEqual(covered, [], `at ${width}px`);
  }
} finally {
  await browser.close();
}
console.log('PASS running-head');
