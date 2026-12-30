// The buttons that mark a whole place as a question: on a drill card, in the
// sheet a concept opens in, and beside a section, by pointer, key and touch.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { baseUrl as BASE } from './support/base.mjs';
import { askAbout, openQuestions, takeAway } from './support/questions.mjs';

const LESSON = 'Writing/lessons/japanese/L01.md';
const CONCEPT = 'Concepts/japanese/は.md';
const NOTE = 'Notes/Reading flow.md';

const places = async () => (await openQuestions()).map(({ path, anchor, body }) => ({ path, anchor, ...(body ? { body } : {}) }));
const pressed = (page, button, state) => button.and(page.locator(`[aria-pressed="${state}"]:enabled:not([aria-disabled="true"])`)).waitFor({ timeout: 4000 });

const browser = await chromium.launch({ channel: 'chrome', headless: true });
const open = async (path, { sections = 'hover', ...options } = {}) => {
  const context = await browser.newContext({ viewport: { width: 1440, height: 800 }, ...options });
  await context.addCookies([{ name: 'yomihon_sectionbuttons', value: sections, url: BASE }]);
  const page = await context.newPage();
  await page.goto(BASE + path);
  return page;
};
try {
  assert.deepEqual(await places(), []);

  // A question set on a phone is there after a reload; the second press takes it
  // away, but never one the reader wrote words in.
  const lesson = await open(`/notes/${LESSON}`, { viewport: { width: 390, height: 844 } });
  const card = lesson.locator('.y-slotcard [data-question-control] button').first();
  const anchor = await lesson.locator('.y-slotcard__abstract[id]').first().getAttribute('id');
  await pressed(lesson, card, false);
  await card.click();
  await pressed(lesson, card, true);
  assert.deepEqual(await places(), [{ path: LESSON, anchor }]);
  await lesson.reload();
  await pressed(lesson, card, true);
  await card.click();
  await pressed(lesson, card, false);
  assert.deepEqual(await places(), []);
  await askAbout(LESSON, anchor, 'why this particle');
  await lesson.reload();
  await pressed(lesson, card, true);
  await card.click();
  await lesson.waitForFunction(() => document.querySelector('[data-marks-status]').textContent.trim() !== '');
  assert.deepEqual(await places(), [{ path: LESSON, anchor, body: 'why this particle' }]);
  await takeAway(({ path }) => path === LESSON);

  // In the concept sheet the question belongs to the concept's note, its words
  // are as safe, and a change the server did not take is said beside the button.
  const sheet = lesson.locator('[data-concept-sheet][open] [data-question-control] button');
  const said = lesson.locator('[data-concept-sheet] .y-question__said');
  const openSheet = async () => {
    await lesson.reload();
    await lesson.locator('[data-concept][href*="#"]').first().click();
  };
  await askAbout(CONCEPT, 'scheduling-details', 'which clock');
  await openSheet();
  await pressed(lesson, sheet, true);
  await sheet.click();
  await said.filter({ hasText: /./ }).waitFor();
  assert.deepEqual(await places(), [{ path: CONCEPT, anchor: 'scheduling-details', body: 'which clock' }]);
  await takeAway(({ path }) => path === CONCEPT);
  await openSheet();
  await pressed(lesson, sheet, false);
  await sheet.click();
  await pressed(lesson, sheet, true);
  assert.deepEqual(await places(), [{ path: CONCEPT, anchor: 'scheduling-details' }]);
  await lesson.route('**/mark/**', (route) => route.abort());
  const before = await said.textContent();
  await sheet.click();
  await lesson.waitForFunction((words) => document.querySelector('[data-concept-sheet] .y-question__said').textContent !== words, before);
  await pressed(lesson, sheet, true);
  assert.equal((await places()).length, 1);
  await takeAway(({ path }) => path === CONCEPT);

  // The buttons beside a section wait for the pointer to rest or the keyboard
  // to arrive; on a touch screen, or when the reader asks, they are always there.
  const note = await open(`/notes/${encodeURI(NOTE)}`);
  const section = note.locator('.y-prose .y-sect').nth(1);
  const button = section.locator('[data-section-mark]');
  const drawn = (value) => note.waitForFunction(([wanted]) => getComputedStyle(document.querySelectorAll('.y-prose .y-sect')[1].querySelector('[data-section-mark]')).opacity === wanted, [value], { timeout: 2000 });
  await pressed(note, button, false);
  await section.scrollIntoViewIfNeeded();
  await drawn('0');
  await section.locator('h3').hover();
  await drawn('1');
  await note.mouse.move(5, 5);
  await drawn('0');
  await button.focus();
  await note.keyboard.press('Shift+Tab');
  await note.keyboard.press('Tab');
  await drawn('1');
  await note.keyboard.press('Enter');
  await pressed(note, button, true);
  await note.evaluate(() => document.activeElement.blur());
  await note.waitForTimeout(600);
  await drawn('1');
  await takeAway(({ path }) => path === NOTE);
  for (const options of [{ hasTouch: true, isMobile: true }, { sections: 'always' }]) {
    const page = await open(`/notes/${encodeURI(NOTE)}`, options);
    const { opacity, pointerEvents } = await page.locator('[data-section-mark]').first().evaluate((element) => ({ ...getComputedStyle(element) }));
    assert.equal(opacity, '1', JSON.stringify(options));
    assert.notEqual(pointerEvents, 'none');
  }
} finally {
  await browser.close();
  await takeAway(({ path }) => [LESSON, CONCEPT, NOTE].includes(path));
}
console.log('PASS question-marks');
