// The control in the header copies the note's path with the line of the section
// being read, and a refused clipboard leaves the path to copy by hand.
import assert from 'node:assert/strict';
import { join } from 'node:path';

import { baseUrl, done, open } from './support/open.mjs';

const root = process.env.YOMIHON_FIXTURE_ROOT;
const clipboard = (page) => page.evaluate(() => navigator.clipboard.readText());
const copy = async (page) => {
  const top = await page.evaluate(() => scrollY);
  await page.locator('[data-path-button]').click();
  await page.locator('[data-path-said]').filter({ hasText: /\S/ }).waitFor();
  assert.equal(await page.evaluate(() => scrollY), top, 'copying the path moved the window');
};

{
  const page = await open('/notes/Notes/Back%20restore.md');
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'], { origin: baseUrl });
  await copy(page);
  assert.equal(await clipboard(page), join(root, 'Notes/Back restore.md'), 'above the first section');
  await page.evaluate(() => document.getElementById('the-third-section').scrollIntoView({ behavior: 'instant' }));
  await copy(page);
  assert.equal(await clipboard(page), `${join(root, 'Notes/Back restore.md')}:57`, 'in the third section');

  // Read to the end, every section is the one being read at some point, in the
  // order they stand, the short last ones too.
  await page.goto(`${baseUrl}/notes/Notes/Glass%20Tide.md`);
  const lines = await page.locator('.y-article .y-sect[data-source-line]').evaluateAll((all) => all.map((sect) => sect.dataset.sourceLine));
  const named = [];
  for (let top = 0, end = false; !end; top += 60) {
    end = await page.evaluate((to) => {
      scrollTo({ top: to, behavior: 'instant' });
      return scrollY + innerHeight >= document.documentElement.scrollHeight - 1;
    }, top);
    await copy(page);
    const line = (await clipboard(page)).match(/\.md:(\d+)$/)?.[1];
    if (line && line !== named.at(-1)) named.push(line);
  }
  assert.ok(lines.length > 3);
  assert.deepEqual(named, lines, 'the sections named on the way down Glass Tide.md');
  await page.context().close();
}

{
  const page = await open('/notes/Notes/Back%20restore.md', {
    before: (p) => p.addInitScript(() => { navigator.clipboard.writeText = () => Promise.reject(new Error('refused')); }),
  });
  await copy(page);
  assert.equal(await page.evaluate(() => getSelection().toString()), join(root, 'Notes/Back restore.md'), 'the path left selected');
  await page.keyboard.press('Escape');
  assert.equal(await page.locator('[data-path-said]').textContent(), '', 'the path is still shown after Escape');
}
await done('copy-path');
