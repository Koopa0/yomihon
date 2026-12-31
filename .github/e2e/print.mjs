// Paper carries the note: a fold the author closed is opened, since paper takes
// no press, and what only a screen can use stays off the sheet.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { baseUrl as BASE } from './support/base.mjs';
import { openMarks } from './support/marks.mjs';
import { done } from './support/open.mjs';

const browser = await chromium.launch({ channel: 'chrome', headless: true });
try {
  const page = await browser.newPage({ viewport: { width: 900, height: 900 } });
  const drawn = (selector) => page.locator(selector).evaluateAll((all) => all.some((element) => element.checkVisibility({ visibilityProperty: true }) && element.getBoundingClientRect().height > 0));
  const on = async (media, path) => {
    await page.emulateMedia({ media });
    if (path) await page.goto(BASE + path);
  };

  await on('screen', '/notes/Notes/reading-fidelity.md');
  const body = '.y-prose details.callout:not([open]) > .callout-body';
  assert.equal(await drawn(body), false, 'a closed fold shows its body on the screen');
  await on('print');
  assert.equal(await drawn(body), true, 'a closed fold keeps its body from the paper');

  for (const [path, selectors] of [
    ['/notes/Notes/Reading%20flow.md', ['.y-header', '.y-related', '.y-colophon__foot', '.y-margin__act', '.y-predict', 'nav.y-steps']],
    ['/notes/Examples/code-copy.go', ['.y-crumbs', '.y-metarow']],
    ['/notes/Writing/lessons/japanese/L01.md', ['[data-readaloud-play]', '[data-ruby-toggle]', '[data-speech-rate]']],
    ['/marks', ['.y-choices']],
    ['/courses/Maps/listen.md', ['.y-cover__open', '.y-syl-read']],
  ]) {
    await on('screen', path);
    for (const selector of selectors) assert.equal(await drawn(selector), true, `${path} draws no ${selector}`);
    await on('print');
    for (const selector of selectors) assert.equal(await drawn(selector), false, `${path} prints ${selector}`);
  }

  // Paper does not scroll, so a table fits an A4 sheet.
  await page.setViewportSize({ width: 673, height: 900 });
  await on('print', '/notes/Notes/tables-plates.md');
  const cut = await page.locator('.y-tablewrap').evaluateAll((all) => all.filter((wrap) => wrap.scrollWidth > wrap.clientWidth).map((wrap) => wrap.textContent.trim().slice(0, 30)));
  assert.deepEqual(cut, []);

  // Read in the dark, printed on white.
  await page.context().addCookies([{ name: 'yomihon_theme', value: 'dark', url: BASE }]);
  await on('print', '/notes/Notes/reading-fidelity.md');
  const ink = await page.evaluate(() => [...document.querySelectorAll('.y-prose :is(p, pre, th, td, .callout)')].map((element) => {
    const { color, backgroundColor } = getComputedStyle(element);
    return `${color} on ${backgroundColor}`;
  }));
  const faint = ink.filter((one) => !/^rgb\(([0-9]|[1-9][0-9]), .* on (rgb\(2[45]\d, 2[45]\d, 2[45]\d\)|rgba\(0, 0, 0, 0\))$/.test(one));
  assert.ok(ink.length > 10);
  assert.deepEqual([...new Set(faint)], []);
} finally {
  await browser.close();
}

// A sheet has no margin: a note beside its words is printed after them, and is
// back beside them once the sheet is out.
const { page: marked } = await openMarks({ marks: [{ kind: 'thought', quote: 'Delta passage', body: 'A thought beside it.' }] });
await marked.locator('.y-mnote[data-lifted]').waitFor();
await marked.evaluate(() => addEventListener('beforeprint', () => {
  document.body.dataset.printed = String(document.querySelectorAll('.y-mnote[data-lifted]').length);
}));
await marked.pdf();
assert.equal(await marked.locator('body').getAttribute('data-printed'), '0', 'a note is printed beyond the edge of the sheet');
await marked.locator('.y-mnote[data-lifted]').waitFor();
await done('print');
