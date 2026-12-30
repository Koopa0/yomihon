// The one place a reader keeps: following it back never shows the note anywhere
// else first, a change of it can be taken back, and a page shown again draws the
// bookmark where it is now.
import assert from 'node:assert/strict';

import { arrived } from './support/arrival.mjs';
import { baseUrl, done, open, visit } from './support/open.mjs';

const NOTE = '/notes/Notes/Reading%20flow.md';
const OTHER = '/notes/Notes/alpha.md';

const held = async (page) => {
  const response = await page.context().request.get(`${baseUrl}/bookmark`);
  return response.status() === 204 ? null : response.json();
};
const press = async (page) => {
  await page.locator('[data-mark-button]:visible').click();
  await page.locator('[data-mark-said] button').waitFor();
};
const answered = (page, method) => page.waitForResponse((response) => new URL(response.url()).pathname === '/bookmark' && response.request().method() === method);
// here waits until every control says whether the bookmark is in this note, with
// one ribbon in the text where it is and none where it is not.
const here = (page, want, when) => page.waitForFunction((kept) => {
  const faces = [...document.querySelectorAll('[data-mark-control]')];
  const ribbons = [...document.querySelectorAll('[data-section-bookmark]')].filter((ribbon) => !ribbon.hidden);
  return faces.length > 0 && faces.every((face) => face.hasAttribute('data-mark-kept') === kept
    && face.querySelector('button').hasAttribute('aria-description') === kept) && ribbons.length === (kept ? 1 : 0);
}, want, { timeout: 3000 }).catch(() => assert.fail(`${when}, the note does not say the bookmark is ${want ? 'in' : 'out of'} it`));

const page = await open(NOTE, { height: 900 });
await page.context().request.delete(`${baseUrl}/bookmark`);

// Undo after the press that added it, by the button.
await visit(page, NOTE);
await page.evaluate(() => scrollTo(0, 1100));
await press(page);
await Promise.all([answered(page, 'DELETE'), page.locator('[data-mark-said] button').click()]);
assert.equal(await held(page), null);

// Undo after the press that moved it here from another note, by the keyboard. The
// note's row in the sidebar follows both.
await press(page);
const first = await held(page);
await visit(page, OTHER);
await press(page);
assert.equal((await held(page)).path, 'Notes/alpha.md');
const row = page.locator('#_y-nav-rail a[aria-current="page"] .y-bookmark');
await row.waitFor({ state: 'attached' });
await Promise.all([answered(page, 'PUT'), page.keyboard.press('Control+z')]);
assert.deepEqual(await held(page), first);
await here(page, false, 'after the undo');
await row.waitFor({ state: 'detached' });

// The desk removes it and puts it back.
await visit(page, '/');
await Promise.all([answered(page, 'DELETE'), page.locator('[data-bookmark-remove]').click()]);
assert.equal(await held(page), null);
await page.locator('[data-home-continue]').waitFor({ state: 'hidden' });
await Promise.all([answered(page, 'PUT'), page.locator('[data-bookmark-removed] button').click()]);
await page.locator('[data-home-continue]').waitFor();
assert.deepEqual(await held(page), first);

// Back to a page kept by the browser from before the bookmark was moved out of
// it, and from before it was moved in.
await visit(page, NOTE);
await here(page, true, 'opened with the bookmark in it');
await visit(page, OTHER);
await press(page);
await page.goBack();
await here(page, false, 'gone back to after the bookmark left it');
const moved = await page.context().request.put(`${baseUrl}/bookmark`, { data: { path: first.path, anchor: first.anchor, offset: 1, identity: '0'.repeat(64) } });
assert.equal(moved.status(), 200);
await page.evaluate(() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })));
await here(page, true, 'shown again after the bookmark came to it');

// Back to the desk leads to the note the bookmark has moved to since.
await visit(page, '/');
await visit(page, OTHER);
await press(page);
await page.goBack();
await page.locator('[data-continue-link][href*="alpha.md"]').waitFor();

// An answer that began before a press does not undo what the press drew.
await page.addInitScript(() => {
  const real = window.fetch;
  window.fetch = (input, init) => (String(input).endsWith('/bookmark') && (init?.method ?? 'GET') === 'GET'
    ? new Promise((resolve) => { window.letThrough = () => resolve(new Response(null, { status: 204 })); })
    : real(input, init));
});
await visit(page, NOTE);
await press(page);
await page.evaluate(() => { window.letThrough(); return new Promise((resolve) => { setTimeout(resolve, 100); }); });
await here(page, true, 'after a late answer');
await page.context().close();

// Followed back, on a phone too, the note is at the words it was kept at in every
// frame in which the column can be seen, also when the script comes late. A script
// later than the 400ms the stylesheet waits for it finds the column shown already,
// so what such a slow machine paints after that is not counted. The place this
// browser keeps by itself is off, since it would hide a wrong landing.
for (const { width, late } of [{ width: 1440, late: 0 }, { width: 390, late: 150 }]) {
  const reader = await open(NOTE, { width: 1440, height: 900, reducedMotion: 'no-preference', cookies: { position: 'off' } });
  await reader.evaluate(() => scrollTo(0, 1250));
  await press(reader);
  assert.equal(await reader.evaluate(() => scrollY), 1250, 'the press moved the note');
  const { anchor, offset } = await held(reader);
  assert.ok(offset > 60, 'the place is too near its heading to tell the two apart');
  await reader.setViewportSize({ width, height: 844 });
  await visit(reader, '/');
  await reader.addInitScript(() => {
    window.frames_ = [];
    const sample = () => {
      const column = document.querySelector('.y-main');
      const givenUp = performance.now() > 400 && document.documentElement.dataset.arrival;
      if (column && !givenUp && getComputedStyle(column).visibility === 'visible') window.frames_.push(scrollY);
      requestAnimationFrame(sample);
    };
    requestAnimationFrame(sample);
  });
  if (late) {
    await reader.route('**/static/yomihon.js{,?*}', async (route) => {
      await new Promise((resolve) => { setTimeout(resolve, late); });
      await route.continue();
    });
  }
  await reader.locator('[data-home-continue] [data-continue-link]').click();
  await reader.waitForURL('**/Reading%20flow.md**');
  await arrived(reader);
  await reader.waitForTimeout(500);
  const at = await reader.evaluate(async () => (await import('/static/place.js')).placeAtReadingLine());
  assert.equal(at.anchor, anchor);
  assert.ok(Math.abs(at.offset - offset) <= 2, `the bookmark is ${offset} below its heading and the note opened at ${at.offset}`);
  const place = await reader.evaluate(() => scrollY);
  const frames = await reader.evaluate(() => window.frames_);
  const wrong = frames.filter((top) => Math.abs(top - place) > 4);
  assert.ok(frames.length > 0 && wrong.length === 0, `at ${width}px the note was seen at ${wrong} on the way to ${place}`);
  assert.equal(new URL(reader.url()).searchParams.has('at'), false, 'a reload would jump back to the bookmark');

  // With its heading gone from the note there is no place to go to but the top.
  await visit(reader, `${NOTE}?at=900#a-heading-that-is-gone`);
  assert.equal(await reader.evaluate(() => scrollY), 0);
  await reader.context().request.delete(`${baseUrl}/bookmark`);
  await reader.context().close();
}
await done('bookmark');
