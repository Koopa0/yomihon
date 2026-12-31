// The reader's marks on the page and in their list: a note stands beside its
// words, over nothing and cut off by nothing, wherever there is room for it; the
// keys walk, hide and show them; a finger has buttons for them; and a row of the
// list does what it says.
import assert from 'node:assert/strict';

import { begin, choose, drawn, elsewhere, field, finish, keep, openMarks, stored, until } from './support/marks.mjs';
import { baseUrl, done, open, visit } from './support/open.mjs';

const words = ['Alpha passage opens', 'Beta passage follows', 'Gamma passage closes', 'Delta passage stands', 'Epsilon passage', 'Zeta passage is', 'Theta passage opens', 'Kappa passage'];
const long = 'A thought that runs on for some lines of the margin, so that the notes beside it have to make room for one another.';
const frame = (page) => page.evaluate(() => new Promise((settled) => { requestAnimationFrame(() => requestAnimationFrame(() => requestAnimationFrame(settled))); }));

// Notes stand beside their words or, where there is no room, after the paragraph;
// none covers another, reaches out of the window or is drawn where a pointer
// cannot meet it, also when one is pressed or written in.
const wrong = (page) => page.evaluate(() => {
  const found = [];
  const box = (element) => element.getBoundingClientRect();
  const beside = [...document.querySelectorAll('.y-prose :is(.y-mnote, .y-mfield), .y-prose .y-margin')].filter((element) => element.checkVisibility() && box(element).width > 0);
  const name = (element) => element.textContent.trim().slice(0, 24) || element.className;
  for (const [i, a] of beside.entries()) {
    for (const b of beside.slice(i + 1)) {
      if (a.contains(b) || b.contains(a)) continue;
      const [p, q] = [box(a), box(b)];
      if (Math.min(p.right, q.right) - Math.max(p.left, q.left) > 1 && Math.min(p.bottom, q.bottom) - Math.max(p.top, q.top) > 1) found.push(`"${name(a)}" stands over "${name(b)}"`);
    }
    if (box(a).right > innerWidth + 1) found.push(`"${name(a)}" reaches out of the window`);
  }
  for (const note of document.querySelectorAll('.y-mnote:not([hidden])')) {
    scrollTo({ top: scrollY + box(note).top - innerHeight / 2, behavior: 'instant' });
    const at = box(note);
    if (document.elementFromPoint(at.left + 12, at.top + at.height / 2)?.closest('.y-mnote') !== note) found.push(`"${name(note)}" cannot be reached`);
    const passage = document.querySelector(`mark[data-mark="${note.dataset.mnote}"]`);
    if (note.dataset.lifted !== undefined && !document.querySelector('.y-mfield') && Math.abs(at.top - box(passage).top) > 175) found.push(`"${name(note)}" stands ${Math.round(at.top - box(passage).top)}px from its words`);
  }
  if (document.documentElement.scrollWidth > innerWidth) found.push('the page scrolls sideways');
  return found;
});
const places = (page) => page.evaluate(() => [...document.querySelectorAll('.y-prose :is(p, li, h2, h3, h4, pre, table)')].filter((element) => !element.closest('.y-mnote, .y-margin, .y-mfield, .y-mbar')).map((element) => Math.round(element.getBoundingClientRect().top + scrollY)).join());

for (const width of [1512, 1000, 390]) {
  const { page, kept } = await openMarks({ width, height: 900, marks: words.map((quote) => ({ kind: 'thought', quote, body: `${quote}: ${long}` })) });
  assert.equal(await page.locator('.y-mnote').count(), words.length);
  assert.deepEqual(await wrong(page), [], `at ${width}px`);
  const text = await places(page);
  for (const { id } of kept) {
    const note = page.locator(`#mn-${id}`);
    await note.evaluate((element) => scrollTo({ top: scrollY + element.getBoundingClientRect().top - 400, behavior: 'instant' }));
    const before = await note.boundingBox();
    await page.mouse.click(before.x + 20, before.y + 10);
    await frame(page);
    assert.ok(await note.locator('[data-act="edit"]').isVisible(), `at ${width}px a note that is pressed shows no actions`);
    assert.ok(Math.abs((await note.boundingBox()).y - before.y) <= 1, `at ${width}px a note moves when it is pressed`);
  }
  assert.equal(await places(page), text, `at ${width}px pressing a note moved the text`);
  assert.deepEqual(await wrong(page), [], `at ${width}px with a note pressed`);

  // The keyboard goes from the words to their note and to what can be done with
  // it, and a field that grows moves what stands below it, though nothing it
  // holds is kept and the page has no answer to draw.
  await page.route('**/mark/*', (route) => (route.request().method() === 'PATCH' ? route.fulfill({ status: 500 }) : route.fallback()));
  await page.locator(`mark[data-mark="${kept[5].id}"]`).first().focus();
  await page.keyboard.press('Tab');
  assert.equal(await page.evaluate(() => document.activeElement.dataset.mnote), kept[5].id, `at ${width}px Tab does not go from the words to their note`);
  await page.keyboard.press('Tab');
  assert.equal(await page.evaluate(() => document.activeElement.dataset.act), 'edit');
  await page.locator(`#mn-${kept[0].id}`).focus();
  await page.keyboard.press('Enter');
  await field(page).waitFor();
  await page.keyboard.type('\n1\n2\n3\n4\n5\n6\n7\n8\n9');
  await page.locator('.y-mfield__said').waitFor();
  await frame(page);
  assert.deepEqual(await wrong(page), [], `at ${width}px with a field that has grown`);
  await page.context().close();
}

// Alone beside an item of a list, a note stands in the margin and is not cut off
// by the item.
{
  const { page } = await openMarks({ height: 900, marks: [{ kind: 'thought', quote: 'Zeta passage is', body: long }] });
  await page.locator('.y-mnote[data-lifted]').waitFor();
  assert.deepEqual(await wrong(page), [], 'beside an item of a list');
  await page.context().close();
}

// Marking and opening the field move no word of the text, a drag that begins on
// the first letter of a mark chooses, and the state of a mark shows on it.
{
  const { page, kept } = await openMarks({
    marks: [
      { kind: 'highlight', quote: 'Alpha passage opens' },
      { kind: 'thought', quote: 'Gamma passage closes', body: 'a thought' },
      { kind: 'question', quote: 'Kappa passage', body: 'why so' },
    ],
  });
  const before = await places(page);
  await begin(page, 'Theta passage opens', 'beside the text');
  await frame(page);
  assert.equal(await places(page), before, 'marking moved the text');
  await finish(page);

  const passage = await page.locator(`mark[data-mark="${kept[0].id}"]`).first().boundingBox();
  await page.mouse.move(passage.x + 1, passage.y + passage.height / 2);
  await page.mouse.down();
  await page.mouse.move(passage.x + passage.width + 60, passage.y + passage.height / 2, { steps: 8 });
  await page.mouse.up();
  assert.ok((await page.evaluate(() => String(getSelection()))).startsWith('Alpha passage'), 'a drag that begins on a mark chooses nothing');
  await page.evaluate(() => getSelection().removeAllRanges());

  // } walks the marks as they stand in the text and { goes back.
  await page.evaluate(() => { document.activeElement.blur(); scrollTo({ top: 0, behavior: 'instant' }); });
  const at = () => page.evaluate(() => document.activeElement.closest('mark, .y-mnote')?.dataset.mark ?? document.activeElement.dataset.mnote);
  const inText = await page.evaluate(() => [...new Set([...document.querySelectorAll('mark[data-mark]')].map((mark) => mark.dataset.mark))]);
  for (const id of inText) {
    await page.keyboard.press('}');
    assert.equal(await at(), id, '} does not go to the next mark');
  }
  await page.keyboard.press('{');
  assert.equal(await at(), inText.at(-2), '{ does not go to the mark before');

  // A mark in a closed fold is met where the fold stands, and opens it.
  const folded = await page.context().newPage();
  const path = 'Notes/prose-type.md';
  const met = [];
  for (const quote of ['寫偏斜是一種競爭條件的通稱', '讀者要按一下才看得到這一行', '作者預設打開的摺疊']) met.push((await keep(page, { kind: 'highlight', quote, path })).id);
  await visit(folded, `/notes/${path}`);
  for (const id of met) {
    await folded.keyboard.press('}');
    assert.equal(await folded.evaluate(() => document.activeElement.dataset.mark), id, '} does not go through a closed fold');
  }
  await folded.close();

  // m hides every mark, for the next page too; } then says so and offers them.
  const thought = page.locator(`#mn-${kept[1].id}`);
  const wash = () => page.locator(`mark[data-mark="${kept[1].id}"]`).first().evaluate((mark) => getComputedStyle(mark).backgroundColor);
  const washed = await wash();
  await page.keyboard.press('m');
  await thought.waitFor({ state: 'hidden' });
  assert.notEqual(await wash(), washed, 'a hidden mark is still washed');
  assert.equal(await page.locator(`mark[data-mark="${kept[1].id}"]`).first().evaluate((mark) => mark.tabIndex), -1, 'the keyboard still stops on a hidden mark');
  await page.keyboard.press('}');
  await page.locator('[data-mstatus-said]').filter({ hasText: /\S/ }).waitFor();
  await page.reload();
  assert.equal(await thought.isVisible(), false, 'the marks are back on the next page');
  await page.keyboard.press('}');
  await page.click('[data-mstatus-act]');
  await thought.waitFor();

  // A question about a whole section is on its button, beside it and in the vault.
  const button = page.locator('[data-section-mark]').first();
  const asked = page.locator(`.y-mnote[data-anchor="${await button.getAttribute('data-section-anchor')}"]`);
  const pressed = (want) => until(async () => (await button.getAttribute('aria-pressed')) === String(want), `the button of the section is not pressed=${want}`);
  await button.focus();
  await page.keyboard.press('Enter');
  await pressed(true);
  await asked.focus();
  await page.keyboard.press('r');
  await pressed(false);
  await button.focus();
  await page.keyboard.press('Enter');
  await pressed(true);
  await page.keyboard.press('Enter');
  await pressed(false);
  await page.context().close();
}

// A finger has no key and no hover: the buttons of the sections are in view, and
// those of the chosen words stand at the bottom of the window.
{
  const { page } = await openMarks({ width: 390, height: 844, hasTouch: true, isMobile: true });
  const inside = (selector) => page.locator(selector).evaluateAll((elements) => elements.filter((element) => element.checkVisibility({ opacityProperty: true })).map((element) => element.getBoundingClientRect()).filter((box) => box.width > 0 && box.left >= 0 && box.right <= innerWidth + 0.5).length);
  assert.ok((await inside('.y-prose .y-sect .y-margin button')) >= 2, 'a finger finds no buttons beside the sections');
  await choose(page, 'Beta passage follows it');
  const bar = await page.locator('[data-marks-toolbar]').boundingBox();
  assert.ok(bar.x >= 0 && bar.x + bar.width <= 390 && bar.y > 422 && bar.y + bar.height <= 844, `the buttons of the chosen words stand at ${JSON.stringify(bar)}`);
  await page.locator('[data-mbar="question"]').tap();
  await until(async () => (await drawn(page)).some((mark) => mark.kind === 'question' && mark.text === 'Beta passage follows it'), 'a tap does not mark the chosen words');
  const question = page.locator('.y-mnote[data-state="question"]');
  const id = await question.getAttribute('data-mnote');
  const addWords = question.locator('[data-act="edit"]');
  assert.ok(await addWords.isVisible(), 'a question needs a way to add words without hover');
  await addWords.tap();
  await page.locator('textarea:visible').fill('What came before Beta?');
  await page.locator('.y-mfield__done').tap();
  await page.locator('.y-mfield').waitFor({ state: 'hidden' });
  await page.reload();
  assert.equal(await question.getAttribute('data-mnote'), id);
  assert.equal(await question.locator('.y-mnote__words').textContent(), 'What came before Beta?');
  await question.locator('summary').tap();
  assert.equal(await question.locator('[data-act="highlight"]').isVisible(), false, 'changing to a highlight would erase the words');
  await question.locator('[data-act="thought"]').tap();
  await page.locator(`#mn-${id}[data-state="thought"]`).waitFor();
  assert.equal((await stored(page, id)).body, 'What came before Beta?');
  await page.context().close();
}

// The list. A row resolves, deletes and brings back its mark, keeps the keyboard
// among the rows, and does not delete words the reader has not been shown.
{
  const { page, kept: [first, second] } = await openMarks({ marks: [{ kind: 'highlight', quote: 'Alpha passage opens' }, { kind: 'question', quote: 'Theta passage opens', body: 'which one?' }] });
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'], { origin: baseUrl });
  await visit(page, '/marks');
  const row = page.locator(`[data-mark-row="${second.id}"]`);
  const press = async (act) => {
    await row.hover();
    await row.locator(`[data-mark-act="${act}"]`).click();
  };
  const kind = (want) => page.waitForSelector(`[data-mark-row="${second.id}"][data-mark-kind="${want}"]`);
  await press('resolve');
  await kind('resolved');
  await page.keyboard.press('Control+z');
  await kind('question');
  const count = page.locator('#_y-nav-rail a[href="/marks"] .ui-navitem__count');
  const marks = Number(await count.textContent());
  await press('delete');
  await row.waitFor({ state: 'detached' });
  await count.filter({ hasText: new RegExp(`^${marks - 1}$`) }).waitFor({ state: 'attached' });
  await until(() => page.evaluate(() => document.activeElement.closest('[data-mark-row]') !== null), 'after a delete the keyboard is on no row');
  await page.locator('[data-mstatus-act]').click();
  await row.waitFor();

  await elsewhere(page, second.id, { body: 'from the other page' });
  await press('delete');
  await row.filter({ hasText: 'from the other page' }).waitFor();
  assert.equal((await stored(page, second.id)).deleted ?? false, false, 'words the reader never saw were deleted');

  // What is copied is what the server gives for it.
  const clipboard = (want) => until(async () => (await page.evaluate(() => navigator.clipboard.readText())) === want, async () => `the clipboard holds ${JSON.stringify(await page.evaluate(() => navigator.clipboard.readText()))}, want ${JSON.stringify(want)}`);
  const served = async (path) => (await page.context().request.get(baseUrl + path)).text();
  await press('copy');
  await clipboard(await served(`/mark/${second.id}/copy`));
  await page.locator('[data-marks-copy]').click();
  await clipboard(await served('/marks/copy'));

  // Its name leads to the passage, clear of the header, and shows it there though
  // the reader has the marks hidden.
  await page.context().addCookies([{ name: 'yomihon_marks', value: 'hide', url: baseUrl }]);
  assert.equal(await row.locator('a.y-openitem__name').count(), 1);
  await row.locator('a.y-openitem__name').click();
  await page.waitForURL((url) => url.hash === `#mark-${second.id}`);
  await page.locator(`#mn-${second.id}`).waitFor();
  await page.waitForTimeout(300);
  const [top, header] = await page.evaluate((id) => [document.getElementById(`mark-${id}`).getBoundingClientRect().top, document.querySelector('header').getBoundingClientRect().bottom], second.id);
  assert.ok(top >= header && top < 1000, `the passage arrives at ${top}, below a header that ends at ${header}`);

  // Lighting a passage must not narrow its note, rewrap its words and
  // move the button out from under the pointer.
  const note = page.locator(`#mn-${second.id}`);
  await note.hover();
  await page.mouse.move(0, 0);
  const size = () => note.locator('.y-mnote__words').first().boundingBox();
  const before = await size();
  await note.hover();
  await frame(page);
  assert.deepEqual(await size(), before, 'pointing at a note moved its words');

  // Chosen code is copied with its lines and the note it is from.
  await visit(page, '/notes/Notes/code-copy.md');
  const code = await page.evaluate(() => {
    const pre = [...document.querySelectorAll('.y-prose pre')].find((one) => one.textContent.trim().includes('\n'));
    getSelection().selectAllChildren(pre);
    return pre.textContent.replace(/^\n+|\n+$/g, '');
  });
  await page.locator('[data-marks-toolbar]').waitFor();
  await page.keyboard.press('c');
  await page.locator('[data-marks-status]:not([data-idle])').waitFor();
  const copied = await page.evaluate(() => navigator.clipboard.readText());
  assert.ok(copied.includes(code.split('\n').map((line) => (line === '' ? '>' : `> ${line}`)).join('\n')), copied);
  assert.ok(copied.includes('](Notes/code-copy.md)'), copied);
  await elsewhere(page, first.id);
  await elsewhere(page, second.id);
}

// Without a script the marks and their notes are read all the same.
{
  const seed = await openMarks({ marks: [{ kind: 'thought', quote: 'Kappa passage', body: 'read without a script' }] });
  await seed.page.context().close();
  const page = await open('/notes/Notes/marks-on-page.md', { javaScriptEnabled: false });
  assert.ok(await page.locator('.y-mnote').isVisible(), 'without a script the note is not shown');
  await keep(page, { kind: 'highlight', quote: 'Alpha passage' });
}
await done('marks-page');
