// A link to a heading or a marked block of another note brings that place onto
// the screen just below the header, and Back returns to where the link was.
import assert from 'node:assert/strict';

import { arrived } from './support/arrival.mjs';
import { done, open } from './support/open.mjs';

const NOTE = '/notes/Notes/reading-fidelity.md';
const page = await open(NOTE);

// Each link by its words, and what it names: a heading, a paragraph, an item.
for (const [words, target] of [
  ['Glass Tide#第三節：失約的燈', /^第三節：失約的燈/],
  ['back to the material', /^Sensory material/],
  ['Glass Tide#Fourth-level landing', /^Fourth-level landing/],
  ['Glass Tide#Glass Tide', /^Glass Tide/],
  ['back to the marked line', /^The paragraph a block address/],
  ['back to the marked item', /^A list item carries/],
]) {
  const link = page.locator('.y-prose a').filter({ hasText: new RegExp(`^\\s*${words}\\s*$`) }).first();
  await link.scrollIntoViewIfNeeded();
  const left = await page.evaluate(() => Math.round(scrollY));
  await link.click();
  await page.waitForURL((url) => url.pathname.endsWith('/Glass%20Tide.md'));
  await arrived(page);
  const landed = () => page.evaluate(() => {
    const id = decodeURIComponent(location.hash.slice(1));
    const place = document.getElementById(id);
    if (!place) return { id };
    const box = place.getBoundingClientRect();
    return { id, text: (place.textContent || place.closest('p, li').textContent).trim(), top: Math.round(box.top), header: Math.round(document.querySelector('.y-header').getBoundingClientRect().bottom), end: scrollY + innerHeight >= document.documentElement.scrollHeight - 1 };
  });
  const at = await landed();
  assert.match(at.text ?? '', target, `${words} led to ${JSON.stringify(at)}`);
  assert.ok(at.top >= at.header && (at.top < at.header + 60 || at.end), `${words} came to rest at ${JSON.stringify(at)}`);
  await page.goBack();
  await arrived(page);
  assert.equal(await page.evaluate(() => Math.round(scrollY)), left, `Back from ${words}`);
}

await done('landing');
