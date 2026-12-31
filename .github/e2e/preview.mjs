// The card that shows where a link leads: it opens beside a link the pointer or
// the keyboard rests on, holds the passage that link names, and goes away again.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { arrived } from './support/arrival.mjs';
import { baseUrl as BASE } from './support/base.mjs';

const NOTE = '/notes/Notes/reading-fidelity.md';
const CLAIM = '/notes/Notes/source-locations-claim.md';
const SOURCE = '/notes/Notes/source-locations-source.md';
const LESSON = '/notes/Writing/lessons/japanese/L01.md';

const browser = await chromium.launch({ channel: 'chrome', headless: true });
const visit = async (path, options = {}) => {
  const context = await browser.newContext({ viewport: { width: 1280, height: 800 }, reducedMotion: 'reduce', ...options });
  const page = await context.newPage();
  const asked = [];
  page.on('request', (request) => request.url().startsWith(`${BASE}/preview/`) && asked.push(request.url()));
  await page.goto(BASE + path);
  await arrived(page);
  return { page, asked, close: () => context.close() };
};
const link = (page, words) => page.locator(`main a:text-is("${words}")`);
const card = (page) => page.locator('[data-preview-card]');
const opened = async (page) => {
  await page.waitForSelector('[data-preview-card]:popover-open', { timeout: 4000 });
  return card(page).innerText();
};
const closed = (page) => page.waitForFunction(() => !document.querySelector('[data-preview-card]').matches(':popover-open'), null, { timeout: 2000 });
const rest = async (page, target) => {
  await page.mouse.move(2, 2);
  await target.scrollIntoViewIfNeeded();
  await page.waitForTimeout(200);
  await target.hover();
};
const opensNothing = async (page, asked, target) => {
  const before = asked.length;
  await rest(page, target);
  await page.waitForTimeout(600);
  assert.equal(await card(page).evaluate((it) => it.matches(':popover-open')), false, `a card opened on ${target}`);
  assert.equal(asked.length, before, `an excerpt was asked for by ${target}`);
};

try {
  const { page, asked, close } = await visit(NOTE);
  const material = link(page, 'back to the material');
  await rest(page, material);
  const words = await opened(page);
  assert.match(words, /Glass Tide/);
  const place = await page.evaluate(() => {
    const open = document.querySelector('[data-preview-card]');
    const box = open.getBoundingClientRect();
    const own = document.querySelector('[data-preview-open]').getBoundingClientRect();
    const ids = [...document.querySelectorAll('[id]')].map((element) => element.id);
    return {
      gap: Math.min(Math.abs(box.top - own.bottom), Math.abs(own.top - box.bottom)),
      across: box.left <= own.right && box.right >= own.left,
      inside: box.top >= 0 && box.bottom <= innerHeight && box.left >= 0 && box.right <= innerWidth,
      focus: open.contains(document.activeElement),
      twice: ids.filter((id, i) => ids.indexOf(id) !== i),
    };
  });
  assert.ok(place.gap < 48 && place.across && place.inside, `the card stands at ${JSON.stringify(place)} from its link`);
  assert.equal(place.focus, false);
  assert.deepEqual(place.twice, [], 'the card repeats an id of the page');
  // The pointer can cross into the card to read it, and leaving it closes it.
  await card(page).hover();
  await page.waitForTimeout(400);
  await opened(page);
  await page.mouse.move(2, 2);
  await closed(page);

  // A pointer or focus passing over a link asks for nothing.
  const before = asked.length;
  await material.hover();
  await page.mouse.move(2, 2);
  await material.focus();
  await material.blur();
  await page.waitForTimeout(500);
  assert.equal(asked.length, before);
  await material.focus();
  await opened(page);
  await page.keyboard.press('Escape');
  await closed(page);

  // The passage is the one the link names, by a name of any script and by its
  // place under a heading that shares its name.
  for (const [name, want, not] of [
    ['Glass Tide#第三節：失約的燈', '第三節：失約的燈', null],
    ['second nested child', 'SECOND NESTED PASSAGE', 'FIRST NESTED PASSAGE'],
  ]) {
    await rest(page, link(page, name));
    const text = await opened(page);
    assert.ok(text.includes(want) && !(not && text.includes(not)), `${name} opened ${text.slice(0, 200)}`);
    await page.keyboard.press('Escape');
    await closed(page);
  }
  // A link Tab brings into the window has its card once it is there.
  await page.evaluate(() => {
    document.activeElement.blur();
    scrollTo(0, document.body.scrollHeight);
    const all = [...document.querySelectorAll('a, button, summary, input')].filter((element) => element.checkVisibility() && element.tabIndex >= 0);
    all[all.indexOf([...document.querySelectorAll('.y-prose a')].find((each) => each.textContent === 'back to the material')) - 1].focus({ preventScroll: true });
  });
  await page.waitForTimeout(200);
  await page.keyboard.press('Tab');
  assert.equal(await page.evaluate(() => document.activeElement.textContent), 'back to the material');
  await opened(page);
  await page.keyboard.press('Escape');
  await closed(page);
  await material.blur();
  await material.scrollIntoViewIfNeeded();
  await page.waitForTimeout(200);
  await material.focus();
  await opened(page);
  await page.mouse.wheel(0, 300);
  await closed(page);

  for (const name of ['Glass Tide#A section nobody wrote', 'https://example.invalid/lamps', 'plain.txt']) await opensNothing(page, asked, link(page, name));

  // A card is asked for each time, and one dismissed before its answer arrives
  // stays away.
  let held;
  await page.route(`${BASE}/preview/**`, async (route) => {
    const response = await route.fetch();
    if (held) await held.promise;
    await route.fulfill({ response, body: (await response.text()).replace(/(<[^>]*data-preview-body[^>]*>)/, '$1<p>CHANGED SINCE</p>') }).catch(() => {});
  });
  await rest(page, material);
  assert.match(await opened(page), /CHANGED SINCE/);
  await page.keyboard.press('Escape');
  await closed(page);
  held = Promise.withResolvers();
  const [pending] = await Promise.all([
    page.waitForRequest(`${BASE}/preview/**`, { timeout: 4000 }),
    rest(page, material),
  ]);
  await page.keyboard.press('Escape');
  held.resolve();
  await pending.response();
  await page.waitForTimeout(300);
  assert.equal(await card(page).evaluate((it) => it.matches(':popover-open')), false, 'a dismissed card opened when its answer arrived');
  await close();

  // The sources a claim declares, beside the note and in the last block on a phone.
  for (const width of [1600, 390]) {
    const claim = await visit(CLAIM, { viewport: { width, height: 900 } });
    const sources = claim.page.locator('[data-preview-sources]:visible');
    const methods = sources.getByRole('link', { name: 'Method evidence' });
    await rest(claim.page, methods);
    const text = await opened(claim.page);
    assert.ok(text.includes('Only a frozen event handbook was tested.') && !text.includes('Changing team documents were not tested.'), text);
    await claim.page.keyboard.press('Escape');
    await closed(claim.page);
    await opensNothing(claim.page, claim.asked, sources.locator('a.wikilink-degraded'));
    if (width > 390) await opensNothing(claim.page, claim.asked, claim.page.locator('a.y-steps__link').first());
    await methods.click();
    await claim.page.waitForURL(`${BASE}${SOURCE}#methods`);
    await claim.close();
  }
  const cited = await visit(SOURCE);
  await opensNothing(cited.page, cited.asked, cited.page.locator('.y-related__list:not([data-preview-sources]) a[href^="/notes/"]:visible').first());
  await cited.close();
  // A concept opens its own sheet, so it has no card.
  const lesson = await visit(LESSON);
  await opensNothing(lesson.page, lesson.asked, lesson.page.locator('main a.concept-link').first());
  await lesson.close();

  // On a touch screen a tap follows the link and nothing opens over it.
  const touch = await visit(NOTE, { hasTouch: true, isMobile: true });
  await opensNothing(touch.page, touch.asked, link(touch.page, 'back to the material'));
  await touch.close();
} finally {
  await browser.close();
}
console.log('PASS preview');
