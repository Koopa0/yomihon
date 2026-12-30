// The copy button on a block of code puts exactly what the author wrote on the
// clipboard, in a note and in the sheet a concept opens in, and a browser that
// refuses the clipboard leaves the code selected to copy by hand.
import assert from 'node:assert/strict';

import { done, open } from './support/open.mjs';

const PROGRAM = 'package main\n\nimport "fmt"\n\nfunc main() {\n\tch := make(chan string, 1)\n\tch <- "雪 & <tag>"\n\n\tfmt.Println(<-ch)\n}\n';
const PLAIN = 'plain\t<-\n\nlast line\n';
const EMBEDDED = 'embedded <-\n\tindent\n';
const CONCEPT = 'concept <-\n\tindent\n';

const copies = async (page, scope, expected) => {
  const buttons = page.locator(`${scope} [data-codecopy-button]:visible`);
  assert.equal(await buttons.count(), expected.length, `copy buttons in ${scope}`);
  for (const [i, code] of expected.entries()) {
    await buttons.nth(i).press('Enter');
    await buttons.nth(i).locator('..').locator('[data-codecopy-reply]').filter({ hasText: /\S/ }).waitFor();
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), code);
  }
};

const permissions = ['clipboard-read', 'clipboard-write'];
const note = await open('/notes/Notes/code-copy.md', { permissions });
await copies(note, '.y-article', [PROGRAM, PLAIN, EMBEDDED]);

const lesson = await open('/notes/Writing/lessons/japanese/code-copy-lesson.md', { permissions });
for (let opening = 0; opening < 2; opening += 1) {
  await lesson.locator('a[data-concept]').first().click();
  await lesson.locator('[data-concept-sheet][open] pre').waitFor();
  await copies(lesson, '[data-concept-sheet]', [CONCEPT]);
  await lesson.keyboard.press('Escape');
}

for (const kind of ['denied', 'absent']) {
  const page = await open('/notes/Notes/code-copy.md', {
    before: (p) => p.addInitScript((how) => {
      Object.defineProperty(navigator, 'clipboard', { value: how === 'absent' ? undefined : { writeText: () => Promise.reject(new Error('denied')) } });
    }, kind),
  });
  const button = page.locator('[data-codecopy-button]').first();
  await button.click();
  const reply = page.locator('[data-codecopy-reply]').first();
  await reply.filter({ hasText: /\S/ }).waitFor();
  assert.equal(await reply.textContent(), await button.getAttribute('data-codecopy-failed'));
  assert.equal(await page.evaluate(() => getSelection().getRangeAt(0).toString()), PROGRAM, `with the clipboard ${kind}`);
}
await done('code-copy');
