// Behavior lock for taking back what a press did to the bookmark. There is one
// bookmark, so a press on another note takes the place out of the first; the
// reader is told, and one press puts it back. The desk lets the bookmark go, and
// puts it back too.
//
// Env: YOMIHON_BASE and PAGE_PATH, a note long enough to scroll.
import { arrived } from './support/arrival.mjs';
import { chromium } from 'playwright-core';

import { baseUrl as BASE } from './support/base.mjs';
const PAGE = process.env.PAGE_PATH || '/notes/Notes/reading-fidelity.md';
const OTHER = '/notes/Notes/alpha.md';

const want = (holds, message) => {
  if (!holds) throw new Error(`FAIL bookmark-undo: ${message}`);
};

const browser = await chromium.launch({ channel: 'chrome', headless: true });
let exit = 0;
try {
  const context = await browser.newContext({ viewport: { width: 1280, height: 900 } });
  const page = await context.newPage();
  const held = () => page.evaluate(async () => {
    const response = await fetch('/bookmark', { cache: 'no-store' });
    return response.status === 204 ? null : response.json();
  });
  const open = async (path) => {
    await page.goto(BASE + path, { waitUntil: 'load' });
    await arrived(page);
  };
  const offered = (label) => page.locator('[role="status"] button', { hasText: /./ }).filter({ visible: true }).first()
    .waitFor({ timeout: 4000 }).catch(() => want(false, `${label}: the page offers no way back`));
  const answered = (method) => page.waitForResponse((response) => new URL(response.url()).pathname === '/bookmark' && response.request().method() === method, { timeout: 4000 })
    .catch(() => want(false, `the page sent no ${method}`));

  await open('/');
  await page.evaluate(() => fetch('/bookmark', { method: 'DELETE' }));

  // The first press adds it, and its undo takes it away again.
  await open(PAGE);
  await page.evaluate(() => window.scrollTo(0, 900));
  await page.locator('[data-mark-button]').click();
  await offered('after the first press');
  await Promise.all([answered('DELETE'), page.locator('[data-mark-said] button').click()]);
  want(await held() === null, 'undoing the press that added the bookmark left one behind');

  // A press on another note moves it, and the keyboard's undo puts it back as
  // it was.
  await page.locator('[data-mark-button]').click();
  await offered('after the press that is moved');
  const first = await held();
  await open(OTHER);
  await page.locator('[data-mark-button]').click();
  await offered('after the press that moves it');
  want((await held()).path !== first.path, 'the press on the second note did not move the bookmark');
  await Promise.all([answered('PUT'), page.keyboard.press('Control+z')]);
  const back = await held();
  want(JSON.stringify(back) === JSON.stringify(first), `the undo put back ${JSON.stringify(back)}, want ${JSON.stringify(first)}`);
  await page.waitForFunction(() => !document.querySelector('[data-mark-kept]'), null, { timeout: 4000 })
    .catch(() => want(false, 'the note still draws the bookmark that was put back in another'));

  // The desk removes it, and puts it back.
  await open('/');
  await Promise.all([answered('DELETE'), page.locator('[data-bookmark-remove]').click()]);
  await offered('after the bookmark is removed');
  want(await held() === null, 'the desk kept the bookmark it was told to remove');
  want(!(await page.locator('[data-home-continue]').isVisible()), 'the desk still offers a bookmark that is gone');
  await Promise.all([answered('PUT'), page.locator('[data-bookmark-removed] button').click()]);
  await page.locator('[data-home-continue]').waitFor({ timeout: 4000 });
  want(JSON.stringify(await held()) === JSON.stringify(first), 'the desk put back another bookmark than the one it removed');
  console.log('PASS bookmark-undo: a bookmark added, moved or removed is as it was after one undo');
} catch (error) {
  console.error(error.message);
  exit = 1;
} finally {
  await browser.close();
}
process.exit(exit);
