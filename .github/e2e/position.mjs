// A note opens where the reader last stopped in it: at the same words, before
// anything else is seen, and only while the setting is on.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { baseUrl as BASE } from './support/base.mjs';
import { arrived } from './support/arrival.mjs';
import { frames, KEY, openNote, scrollTop, settled, storedPlaces, waitForPlace } from './support/position.mjs';

const NOTE = '/notes/Notes/Back%20restore.md';
const PATH = 'Notes/Back restore.md';
const LONG = '/notes/Notes/Glass%20Tide.md';
const LONG_PATH = 'Notes/Glass Tide.md';

const near = (got, want, message, within = 2) => assert.ok(Math.abs(got - want) <= within, `${message}: at ${got}, want ${want}`);

const stopAt = async (page, id, below) => {
  await page.evaluate(([section, px]) => {
    window.scrollTo(0, Math.round(document.getElementById(section).getBoundingClientRect().top + window.scrollY + px));
  }, [id, below]);
  await frames(page);
  return scrollTop(page);
};

const serveChanged = (page, change) => page.route(`**${NOTE}`, async (route) => {
  const response = await route.fetch();
  const body = await response.text();
  const changed = change(body);
  assert.notEqual(changed, body, 'the note was served unchanged');
  await route.fulfill({ response, body: changed });
});

const browser = await chromium.launch({ channel: 'chrome', headless: true });
const open = async (width = 1280) => {
  const context = await browser.newContext({ viewport: { width, height: 800 } });
  return { context, page: await context.newPage() };
};
try {
  // Under the header, deep in a section on a phone, and in the last screen,
  // where the reading line is no longer near the top of the window.
  for (const [note, path, width, stop, anchor] of [
    [NOTE, PATH, 1280, (page) => stopAt(page, 'the-third-section', -40), 'the-third-section'],
    // Only the gap before the heading remains below the header. Keep
    // both the section the reader sees and the space above its title.
    [NOTE, PATH, 375, (page) => page.evaluate(() => {
      const row = document.getElementById('the-third-section').closest('.y-sect');
      const bottom = row.previousElementSibling.getBoundingClientRect().bottom;
      window.scrollBy(0, Math.ceil(bottom - document.querySelector('.y-header').getBoundingClientRect().bottom));
    }), 'the-third-section'],
    [NOTE, PATH, 375, (page) => stopAt(page, 'the-fourth-section', 300), 'the-fourth-section'],
    [LONG, LONG_PATH, 1280, (page) => page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight - innerHeight - 400))],
    [LONG, LONG_PATH, 1280, (page) => page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))],
  ]) {
    const { context, page } = await open(width);
    await openNote(page, BASE, note);
    await stop(page);
    await frames(page);
    const left = await scrollTop(page);
    const kept = await waitForPlace(page, path);
    assert.ok(kept && left > 400, `${path} kept ${JSON.stringify(kept)} after the reader stopped at ${left}`);
    if (anchor) assert.equal(kept.anchor, anchor);
    await page.goto(`${BASE}/`);
    const resume = page.locator('[data-resume] a');
    assert.equal(await resume.getAttribute('href'), note);
    assert.equal(await resume.getAttribute('title'), path);
    assert.equal(await resume.textContent(), path.split('/').at(-1).replace(/\.md$/, ''));
    await resume.click();
    await page.waitForURL(BASE + note);
    await arrived(page);
    await settled(page);
    await frames(page);
    near(await scrollTop(page), left, `${path} at ${width}px, opened again`);
    await context.close();
  }

  // A paragraph that filled a phone screen can shrink to a few lines.
  // Reopen at its end even when the old depth would skip the section.
  {
    const { context, page } = await open(375);
    await openNote(page, BASE, NOTE);
    await stopAt(page, 'the-fourth-section', -180);
    assert.equal((await waitForPlace(page, PATH))?.anchor, 'the-third-section');
    await page.goto(BASE);
    await page.setViewportSize({ width: 1280, height: 800 });
    await openNote(page, BASE, NOTE);
    const visible = await page.evaluate(() => {
      const end = document.getElementById('the-fourth-section').closest('.y-sect').previousElementSibling;
      const box = end.getBoundingClientRect();
      return box.top < innerHeight && box.bottom > document.querySelector('.y-header').getBoundingClientRect().bottom;
    });
    assert.ok(visible, 'reflow took the reader past the end of the saved section');
    await context.close();
  }

  // The words stay put when the author adds something above them; a section that
  // is gone, or a place kept in another vault at this address, opens the note at
  // its top; an address naming a section wins.
  {
    const { context, page } = await open();
    await openNote(page, BASE, NOTE);
    const left = await stopAt(page, 'the-third-section', 250);
    const kept = await waitForPlace(page, PATH);
    const sectionTop = () => page.evaluate(() => document.getElementById('the-third-section').getBoundingClientRect().top + window.scrollY);
    const before = await sectionTop();
    await page.goto(`${BASE}/`);
    await serveChanged(page, (body) => body.replace(/<div class="y-prose"[^>]*>/, '$&<div style="height:500px"></div>'));
    await openNote(page, BASE, NOTE);
    const moved = (await sectionTop()) - before;
    assert.ok(moved >= 500);
    near(await scrollTop(page), left + moved, 'with a block added above, the note opened');

    await page.unrouteAll();
    await serveChanged(page, (body) => body.replace('id="the-third-section"', 'id="renamed"'));
    await page.goto(`${BASE}/`);
    await openNote(page, BASE, NOTE);
    near(await scrollTop(page), 0, 'with its section gone the note opened');
    assert.equal(await page.evaluate(() => getComputedStyle(document.querySelector('.y-main')).visibility), 'visible');

    await page.unrouteAll();
    const keep = (place) => page.evaluate(([key, only]) => localStorage.setItem(key, JSON.stringify([only])), [KEY, place]);
    await page.goto(`${BASE}/`);
    await keep({ ...kept, vault: 'another' });
    await page.reload();
    assert.ok(await page.locator('[data-resume]').isHidden(), 'the desk offered a position from another vault');
    await openNote(page, BASE, NOTE);
    near(await scrollTop(page), 0, 'with a place kept in another vault the note opened');
    await page.goto(`${BASE}/`);

    // A saved position can outlive the file. Only following the link should
    // tell the server its path, and a missing file leaves the reader here.
    const gone = { ...kept, path: 'Notes/Moved away.md' };
    await keep(gone);
    const requests = [];
    page.on('request', (request) => {
      if (request.url().includes('Moved%20away.md')) {
        requests.push([request.method(), request.url()]);
      }
    });
    await page.reload();
    const resume = page.locator('[data-resume] a');
    await resume.waitFor();
    assert.deepEqual(requests, []);
    await resume.click();
    await resume.waitFor({ state: 'detached' });
    assert.equal(page.url(), `${BASE}/`, 'the desk led to a missing note');
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
    assert.equal(await resume.count(), 0, 'returning offered the missing note again');
    assert.match(await page.locator('[data-resume] [role=status]').innerText(), /\S/);
    assert.deepEqual(requests, [['HEAD', `${BASE}/raw/Notes/Moved%20away.md`]]);
    assert.deepEqual(await storedPlaces(page), [gone]);

    await keep(kept);
    await openNote(page, BASE, NOTE, { hash: '#the-fifth-section' });
    const heading = await page.evaluate(() => document.getElementById('the-fifth-section').getBoundingClientRect().top);
    assert.ok(heading >= 0 && heading < 200, `the section the address names is at ${heading} in the window`);
    await context.close();
  }

  // The column is not seen anywhere but at the place, even when the module that
  // scrolls there is late, and it is shown all the same when the module fails.
  {
    const { context, page: first } = await open();
    await openNote(first, BASE, NOTE);
    await stopAt(first, 'the-fourth-section', 300);
    const opening = await waitForPlace(first, PATH);
    const { anchor } = opening;
    const top = (id) => document.getElementById(id)?.getBoundingClientRect().top ?? null;
    const want = await first.evaluate(top, anchor);
    await first.close();
    await context.addInitScript((id) => {
      window.seen = [];
      const sample = () => {
        const column = document.querySelector('.y-main');
        if (column && getComputedStyle(column).visibility === 'visible') window.seen.push(document.getElementById(id)?.getBoundingClientRect().top ?? null);
        requestAnimationFrame(sample);
      };
      requestAnimationFrame(sample);
    }, anchor);
    for (const delay of [0, 80, 600]) {
      const page = await context.newPage();
      await page.route('**/static/yomihon.js*', async (route) => {
        await new Promise((resolve) => setTimeout(resolve, delay));
        await route.continue();
      });
      await page.goto(BASE + NOTE);
      await page.waitForFunction(() => window.seen.length > 20);
      await page.locator('.mermaid-diagram svg').first().waitFor({ state: 'attached' });
      await settled(page);
      const wrong = (await page.evaluate(() => window.seen)).filter((y) => y === null || Math.abs(y - want) > 2);
      assert.deepEqual(wrong, [], `with the module ${delay}ms late the column was painted with the section elsewhere than ${want}`);
      // Leaving after a diagram is drawn must not turn the browser's
      // adjustment into a new reading position.
      await page.goto(`${BASE}/`);
      assert.deepEqual(await storedPlaces(page), [opening]);
      await page.close();
    }
    const broken = await context.newPage();
    await broken.route('**/static/yomihon.js*', (route) => route.abort());
    await broken.goto(BASE + NOTE);
    await broken.waitForFunction(() => window.seen.length > 0, null, { timeout: 5000 });
    await context.close();
  }

  // A place is written when the reader leaves or the page is hidden, without
  // waiting for them to be still.
  {
    const { context, page } = await open();
    await openNote(page, BASE, NOTE);
    const written = await page.evaluate(async (key) => {
      // Hide on the first scroll, before the idle timer can elapse between
      // browser round trips. Nothing should have been persisted yet.
      const scrolled = new Promise((resolve) => addEventListener('scroll', resolve, { once: true }));
      window.scrollTo(0, document.getElementById('the-third-section').getBoundingClientRect().top + 200);
      await scrolled;
      if (localStorage.getItem(key) !== null) throw new Error('the test needs an unsaved place');
      Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'hidden' });
      document.dispatchEvent(new Event('visibilitychange'));
      return localStorage.getItem(key);
    }, KEY);
    assert.ok(written, 'nothing was kept when the page was hidden');
    await openNote(page, BASE, LONG);
    await page.evaluate(() => window.scrollTo(0, 1200));
    await frames(page);
    await page.evaluate(() => location.assign('/'));
    await page.waitForURL(`${BASE}/`);
    assert.ok((await storedPlaces(page)).some((place) => place.path === LONG_PATH), 'nothing was kept when the reader left');
    await context.close();
  }

  // The list is capped, and what goes is what was read longest ago.
  {
    const { context, page } = await open();
    await openNote(page, BASE, NOTE);
    await stopAt(page, 'the-third-section', 100);
    const read = await waitForPlace(page, PATH);
    const seeded = Array.from({ length: 1000 }, (_, i) => ({ ...read, path: `Seeded/${i}.md` }));
    await page.evaluate(([key, places]) => localStorage.setItem(key, JSON.stringify(places)), [KEY, [read, ...seeded]]);
    await stopAt(page, 'the-fifth-section', 100);
    await waitForPlace(page, PATH, { changedFrom: JSON.stringify(read) });
    const kept = (await storedPlaces(page)).map((place) => place.path);
    assert.ok(kept.length > 20 && kept.length < 1000, `${kept.length} places are kept`);
    assert.deepEqual(kept, [...seeded.slice(1 - kept.length).map((place) => place.path), PATH]);
    await context.close();
  }

  // A walk to the settings and back finds the same words, in another language or
  // at another size, where larger lines stand a little lower.
  for (const [field, value, how, within] of [['lang', 'en', 'the language', 2], ['textsize', 'xl', 'the text size', 8]]) {
    const { context, page } = await open();
    await openNote(page, BASE, NOTE);
    await stopAt(page, 'the-fourth-section', -50);
    await page.click('.y-prefslink');
    const shown = field === 'lang' ? page.waitForNavigation() : null;
    await page.click(`[data-pref-field="${field}"] input[value="${value}"]`);
    await shown;
    await page.click('.y-prefs__return');
    await page.waitForURL(BASE + NOTE);
    await arrived(page);
    await settled(page);
    const top = await page.evaluate(() => document.getElementById('the-fourth-section').getBoundingClientRect().top);
    near(top, 50, `with ${how} changed on the way, the section`, within);
    await context.close();
  }

  // Off: what was kept goes at once, nothing is written, and it is cleared too
  // when the choice was made where this page could not see it.
  {
    const { context, page } = await open();
    const choose = async (value) => {
      await page.goto(`${BASE}/preferences`);
      await page.click(`[data-pref-field="position"] input[value="${value}"]`);
    };
    await openNote(page, BASE, NOTE);
    await stopAt(page, 'the-third-section', 250);
    const kept = await waitForPlace(page, PATH);
    await choose('off');
    assert.equal(await storedPlaces(page), null);
    await openNote(page, BASE, NOTE);
    near(await scrollTop(page), 0, 'with the setting off the note opened');
    await stopAt(page, 'the-third-section', 250);
    assert.equal(await waitForPlace(page, PATH, { timeout: 1200 }), null);
    await page.evaluate(([key, place]) => {
      addEventListener('pagehide', () => localStorage.setItem('left-with', localStorage.getItem(key) ?? 'nothing'));
      window.scrollTo(0, 600 + place.offset);
    }, [KEY, kept]);
    await page.goto(`${BASE}/`);
    assert.equal(await page.evaluate(() => localStorage.getItem('left-with')), 'nothing');
    await page.evaluate(([key, place]) => localStorage.setItem(key, JSON.stringify([place])), [KEY, kept]);
    await page.reload();
    assert.equal(await storedPlaces(page), null, 'a page drawn with the setting off left a place behind');
    assert.ok(await page.locator('[data-resume]').isHidden(), 'the desk offered a position after opting out');
    await choose('on');
    await openNote(page, BASE, NOTE);
    await stopAt(page, 'the-third-section', 250);
    assert.ok(await waitForPlace(page, PATH), 'turned on again, no place is kept');
    await context.close();
  }
} finally {
  await browser.close();
}

// Back belongs to the browser: the note is put where that visit left it, not at
// the place kept since. Without the back/forward cache the script runs again.
const uncached = await chromium.launch({ channel: 'chrome', headless: true, args: ['--disable-features=BackForwardCache'] });
try {
  const page = await uncached.newPage({ viewport: { width: 1280, height: 800 } });
  await openNote(page, BASE, NOTE);
  await stopAt(page, 'the-second-section', 100);
  const earlier = await waitForPlace(page, PATH);
  const left = await stopAt(page, 'the-fifth-section', 100);
  assert.ok(await waitForPlace(page, PATH, { changedFrom: JSON.stringify(earlier) }));
  await page.goto(`${BASE}/notes/Notes/Reading%20flow%20detour.md`);
  await page.evaluate(([key, place]) => localStorage.setItem(key, JSON.stringify([place])), [KEY, earlier]);
  await page.goBack();
  await page.waitForTimeout(600);
  near(await scrollTop(page), left, 'Back returned the note');
} finally {
  await uncached.close();
}
console.log('PASS position');
