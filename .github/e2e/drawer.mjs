// Where the sidebar cannot stand beside the text it is a drawer: closed it is
// out of reach, open it holds the keyboard, and every way out of it puts the
// reader back on the button that opened it.
import assert from 'node:assert/strict';

import { baseUrl as BASE, done, open } from './support/open.mjs';

const NOTE = '/notes/Notes/cutover.md';
const page = await open(NOTE, { width: 800 });
const button = page.locator('[data-nav-toggle]');
const name = await button.getAttribute('aria-label');
assert.match(name, /\S/);

// Opening the drawer changes what the button reports, never its name.
const checkToggle = async (view, expanded) => {
  const toggle = view.locator('[data-nav-toggle]');
  const named = view.getByRole('button', { name, exact: true, expanded });
  assert.ok(await toggle.and(named).isVisible(), `expected “${name}” with aria-expanded=${expanded}`);
};

// The phone trades the path for the search button. Every icon still needs
// a name and enough room for a finger.
const checkIcons = async (view, phone) => {
  const header = view.getByRole('banner');
  const named = header.getByRole('button', { name: /\S/ }).or(header.getByRole('link', { name: /\S/ }));
  for (const selector of ['[data-nav-toggle]', '[data-mark-button]', 'a[href="/marks"]', 'a[href^="/preferences"]', phone ? '[data-search-open]' : '[data-path-button]']) {
    const icon = header.locator(selector).and(named);
    assert.ok(await icon.isVisible(), `${selector} is missing or has no accessible name`);
    if (phone) {
      const { width, height } = await icon.boundingBox();
      assert.ok(width >= 44 && height >= 44, `${selector} is only ${width} × ${height}px`);
    }
  }
};

const state = () => page.evaluate(() => {
  const rail = document.getElementById('_y-nav-rail');
  return {
    open: rail.checkVisibility() && rail.getBoundingClientRect().right > 0 && !rail.inert,
    behind: document.getElementById('_y-main').inert,
    skip: document.querySelector('.y-skiplink').inert,
    focus: document.activeElement.matches('[data-nav-toggle]') ? 'button' : rail.contains(document.activeElement) ? 'drawer' : 'elsewhere',
  };
});
const settled = () => page.waitForTimeout(50);
const opened = { open: true, behind: true, skip: true, focus: 'drawer' };
const closed = { open: false, behind: false, skip: false, focus: 'button' };

assert.equal((await state()).open, false);
const leave = {
  Escape: () => page.keyboard.press('Escape'),
  'the button': () => button.click(),
  'a press beside it': () => page.mouse.click(780, 400),
};
for (const [how, go] of Object.entries(leave)) {
  await button.press('Enter');
  await settled();
  assert.deepEqual(await state(), opened, 'opened');
  await checkToggle(page, true);
  await go();
  await settled();
  assert.deepEqual(await state(), closed, `left by ${how}`);
  await checkToggle(page, false);
}

// Tab goes round the drawer and the button, both ways, and nowhere else.
await button.press('Enter');
for (const key of ['Shift+Tab', 'Tab']) {
  const walked = [];
  for (let presses = 0; presses < 200 && walked.filter((at) => at === 'button').length < 2; presses += 1) {
    await page.keyboard.press(key);
    walked.push((await state()).focus);
  }
  assert.ok(!walked.includes('elsewhere') && walked.filter((at) => at === 'button').length === 2 && walked.includes('drawer'), `${key} walked ${walked}`);
}

// A word half made in an input method is abandoned with Escape, which is not a
// press for the drawer.
await page.locator('[data-nav-filter]').focus();
await page.evaluate(() => document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', isComposing: true, bubbles: true })));
assert.equal((await state()).open, true, 'Escape inside a composition closed the drawer');

// What the header's search finds would lie under the drawer's shade, so a search
// closes the drawer.
const box = page.locator('.y-header [data-live-search-input]');
await box.click();
assert.equal((await state()).open, false, 'the drawer stays open over a search');
await box.fill('Glass Tide');
await page.locator('[data-live-search-row][href*="Glass%20Tide"]').first().click();
await page.waitForURL('**/Glass%20Tide.md*');
await page.goto(BASE + NOTE);
await button.press('Enter');

// A window made wide enough has the text back.
await page.setViewportSize({ width: 1500, height: 800 });
await page.waitForFunction(() => !document.getElementById('_y-main').inert);
await checkIcons(page, false);

// On a touch screen the filter is left alone: the keyboard would cover the list.
const phone = await open(NOTE, { width: 390, hasTouch: true, isMobile: true });
await checkIcons(phone, true);
await checkToggle(phone, false);
await phone.locator('[data-nav-toggle]').tap();
await phone.waitForFunction(() => document.getElementById('_y-nav-rail').contains(document.activeElement));
await checkToggle(phone, true);
assert.equal(await phone.evaluate(() => document.activeElement.matches('input')), false);
// It opens where the reader is in a long course.
await phone.goto(`${BASE}/notes/Writing/lessons/long-rail/Rail%20lesson%2020.md`);
await phone.locator('[data-nav-toggle]').tap();
await phone.waitForFunction(() => {
  const row = document.querySelector('#_y-nav-rail .ui-navitem[aria-current="page"]').getBoundingClientRect();
  return row.top > 0 && row.bottom <= innerHeight;
});
await done('drawer');
