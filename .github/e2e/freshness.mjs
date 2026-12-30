// An open note says so when its file changes or goes, offers the reload, and
// asks nothing while the reader is looking at another tab.
import assert from 'node:assert/strict';
import { readFile, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';

import { done, open } from './support/open.mjs';

const file = join(process.env.YOMIHON_FIXTURE_ROOT, 'Notes/beta.md');
const authored = await readFile(file);
// The page asks every five seconds; the clock is run for it.
const asks = [];
const page = await open('/notes/Notes/beta.md', {
  before: async (p) => {
    await p.clock.install();
    p.on('request', (request) => { if (request.url().includes('/freshness/')) asks.push(request.url()); });
  },
});
const banner = page.locator('.y-freshness[role="status"]');
const show = (state) => page.evaluate((visibility) => {
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: visibility });
  document.dispatchEvent(new Event('visibilitychange'));
}, state);
const says = async (state) => {
  for (let tries = 0; tries < 40; tries += 1) {
    await page.clock.runFor(5000);
    if (await page.locator(`.y-freshness[data-freshness="${state}"]`).count()) return;
    await new Promise((resolve) => { setTimeout(resolve, 100); });
  }
  assert.fail(`the open note never says its file is ${state}`);
};

try {
  await page.clock.runFor(11_000);
  assert.ok(asks.length >= 2, `a note in view asked ${asks.length} times in eleven seconds`);
  assert.equal(await banner.count(), 0);

  await show('hidden');
  const before = asks.length;
  await page.clock.runFor(30_000);
  assert.equal(asks.length, before, 'a hidden note went on asking');
  await show('visible');
  await page.waitForTimeout(100);
  assert.ok(asks.length > before, 'a note come back to does not ask at once');

  await writeFile(file, `${authored}\nA line written while the note is open.\n`);
  await says('stale');
  await Promise.all([page.waitForEvent('load'), banner.locator('button').click()]);
  await page.getByText('A line written while the note is open.').waitFor();
  assert.equal(await banner.count(), 0);

  await rm(file);
  await says('gone');
} finally {
  await writeFile(file, authored);
}
await done('freshness');
