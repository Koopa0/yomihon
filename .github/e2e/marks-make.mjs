// Marking a note: a highlight, a thought or a question is made of the words
// chosen, changed, deleted and brought back, by the keyboard and by the pointer,
// and a reload draws what the page drew.
import assert from 'node:assert/strict';

import { begin, choose, drawn, elsewhere, field, finish, openMarks, reopen, stored, until } from './support/marks.mjs';
import { done, visit } from './support/open.mjs';

const { page } = await openMarks();
const undo = page.locator('[data-mstatus-act]');
const noted = (id) => page.locator(`#mn-${id}`);
const mark = async (id, on = page) => {
  const it = (await drawn(on)).find((each) => each.id === id);
  return it && `${it.state}: ${it.text} | ${it.note ?? ''}`;
};
const is = (id, want, on = page) => until(async () => (await mark(id, on)) === want, async () => `the page draws ${await mark(id, on)}, want ${want}`);

// A save can reach the server even though the field offers Retry. One click on
// Cancel must take that save back, and leave the words available to Undo.
{
  const quote = 'Alpha passage opens';
  const id = await begin(page, quote);
  const url = `**/mark/${id}`;
  const lose = async (body, held) => {
    await page.route(url, async (route) => {
      if (route.request().method() !== 'PATCH' || route.request().postDataJSON().body !== body) return route.fallback();
      assert.equal((await route.fetch()).status(), 200);
      if (held) await held;
      return route.abort('connectionreset');
    });
  };
  const loseSave = async (body) => {
    await lose(body);
    await field(page).fill(body);
    await page.locator('.y-mfield__retry').waitFor();
    assert.equal((await stored(page, id)).body, body);
  };
  const cancel = async (release) => {
    await page.click('.y-mfield__cancel');
    release?.();
    await field(page).waitFor({ state: 'detached', timeout: 4000 });
    await page.unroute(url);
  };
  await loseSave('first thought');
  await cancel();
  assert.equal((await stored(page, id)).kind, 'highlight');
  await undo.click();
  await is(id, `thought: ${quote} | first thought`);

  // Cancel while the save is still on its way. Both answers are lost.
  await noted(id).focus();
  await page.keyboard.press('Enter');
  let release;
  const held = new Promise((resolve) => { release = resolve; });
  await lose('second thought', held);
  await field(page).fill('second thought');
  await until(async () => (await stored(page, id)).body === 'second thought', 'the save did not reach the server');
  await lose('first thought');
  await cancel(release);
  assert.equal((await stored(page, id)).body, 'first thought');
  await page.locator('[data-mstatus-alert]').filter({ hasText: /\S/ }).waitFor();
  await undo.click();
  await is(id, `thought: ${quote} | first thought`);
  await until(async () => (await undo.textContent()) === '復原', 'a confirmed cancellation has no undo');
  await undo.click();
  await is(id, `thought: ${quote} | second thought`);

  // The other tab changed the mark back to the very same words.
  await noted(id).focus();
  await page.keyboard.press('Enter');
  await loseSave('third thought');
  await elsewhere(page, id, { body: 'elsewhere' });
  await elsewhere(page, id, { body: 'third thought' });
  const { seen } = await stored(page, id);
  await cancel();
  assert.equal((await stored(page, id)).seen, seen, 'cancel wrote over the other tab');
  assert.ok(await undo.isHidden(), 'cancel offered to undo the other tab');
  await reopen(page);
  await is(id, `thought: ${quote} | third thought`);
  await elsewhere(page, id, null);
  await reopen(page);
}

// Neither the answer to creating a thought nor the check for it got through.
// Cancel checks the original id and shows the recovered words before deletion.
{
  let id;
  await page.route('**/mark', async (route) => {
    id = route.request().postDataJSON().id;
    assert.equal((await route.fetch()).status(), 201);
    return route.abort('connectionreset');
  });
  await page.route('**/mark/*', (route) => route.abort());
  await page.locator('[data-section-thought]').first().evaluate((button) => button.click());
  await field(page).fill('a section thought');
  await page.locator('.y-mfield__retry').waitFor();
  await page.click('.y-mfield__cancel');
  await page.locator('[data-mstatus-alert]').filter({ hasText: /\S/ }).waitFor();
  await page.unroute('**/mark');
  await page.unroute('**/mark/*');
  await undo.click();
  await is(id, 'thought:  | a section thought');
  assert.equal((await stored(page, id)).body, 'a section thought');
  await undo.click();
  await until(async () => (await stored(page, id)).deleted, 'the recovered thought was not cancelled');
  await undo.click();
  await is(id, 'thought:  | a section thought');
  await elsewhere(page, id, null);
  await reopen(page);
}

// A previous keystroke already scheduled a save when composition begins.
{
  const input = await page.context().newCDPSession(page);
  const writes = [];
  await page.route('**/mark', (route) => {
    writes.push(route.request().postDataJSON());
    return route.fulfill({ status: 500 });
  });
  await page.locator('[data-section-thought]').first().evaluate((button) => button.click());
  await field(page).fill('已確定');
  await input.send('Input.imeSetComposition', { text: 'ㄓㄨ', selectionStart: 2, selectionEnd: 2 });
  await page.waitForTimeout(450);
  assert.deepEqual(writes, [], 'a pending timer saved an unfinished composition');
  await input.send('Input.insertText', { text: '注' });
  await input.detach();
  await page.locator('.y-mfield__retry').waitFor();
  assert.deepEqual(writes.map((write) => write.body), ['已確定注']);
  await page.unroute('**/mark');

  // Retry resumes typing in the same field, even as its button disappears.
  const { id } = writes[0];
  await page.locator('.y-mfield__retry').click();
  await until(async () => (await stored(page, id)).body === '已確定注', 'retry lost the committed text');
  assert.ok(await field(page).evaluate((text) => document.activeElement === text), 'retry lost the keyboard');
  await page.keyboard.insertText('音');
  await until(async () => (await stored(page, id)).body === '已確定注音', 'typing after retry missed the field');

  // A failed Cancel can be retried, and the cancelled words can be recovered.
  const failCancel = async () => {
    await page.route(`**/mark/${id}`, (route) => route.abort());
    await page.click('.y-mfield__cancel');
    await page.locator('[data-mstatus-alert]').filter({ hasText: /\S/ }).waitFor();
    await page.unroute(`**/mark/${id}`);
    assert.ok(await undo.isVisible(), 'a failed cancellation has no retry');
    assert.equal(await undo.textContent(), '再試一次');
  };
  await failCancel();
  assert.equal((await stored(page, id)).body, '已確定注音');
  await undo.click();
  await until(async () => (await stored(page, id)).deleted, 'retry did not cancel the thought');
  await until(async () => (await undo.textContent()) === '復原', 'cancel cannot be undone');
  await undo.click();
  await is(id, 'thought:  | 已確定注音');

  // A retry may only undo this edit, never one that another tab made since.
  await noted(id).focus();
  await page.keyboard.press('Enter');
  await field(page).fill('a second edit');
  await until(async () => (await stored(page, id)).body === 'a second edit', 'the edit was not kept');
  await failCancel();
  await elsewhere(page, id, { body: 'elsewhere' });
  await page.evaluate(() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })));
  await is(id, 'thought:  | elsewhere');
  await undo.click();
  await until(async () => (await page.locator('[data-mstatus-said]').textContent()).includes('不能復原'), 'retry ignored the newer version');
  assert.ok(await undo.isHidden(), 'a stale cancellation still offers retry');
  assert.equal((await stored(page, id)).body, 'elsewhere');
  await elsewhere(page, id, null);
  await reopen(page);
}

// Each kind, and all of them still there after a reload.
const alpha = await begin(page, 'Alpha passage opens the first section');
await finish(page);
await choose(page, 'Beta passage follows it');
await page.click('[data-mbar="highlight"]');
await field(page).waitFor();
assert.match(await field(page).getAttribute('aria-label'), /Beta passage follows/);
await page.keyboard.type('the tide is late');
await page.keyboard.press('Escape');
await field(page).waitFor({ state: 'detached' });
await choose(page, 'Gamma passage closes the paragraph');
await page.keyboard.press('q');
await until(async () => (await drawn(page)).length === 3, 'the question is not drawn');
const beta = (await drawn(page)).find((each) => each.text.startsWith('Beta')).id;
const gamma = (await drawn(page)).find((each) => each.text.startsWith('Gamma')).id;
const made = async () => {
  await is(alpha, 'highlight: Alpha passage opens the first section | ');
  await is(beta, 'thought: Beta passage follows it | the tide is late');
  await is(gamma, 'question: Gamma passage closes the paragraph | ');
};
await made();
await reopen(page);
await made();

// A question is answered and asked again; a thought is made a question, taken
// back and made one again, with its words.
await noted(gamma).focus();
await page.keyboard.press('r');
await is(gamma, 'resolved: Gamma passage closes the paragraph | ');
await noted(gamma).focus();
await page.keyboard.press('r');
await is(gamma, 'question: Gamma passage closes the paragraph | ');
await noted(beta).focus();
await page.keyboard.press('q');
await is(beta, 'question: Beta passage follows it | the tide is late');
await page.keyboard.press('Control+z');
await is(beta, 'thought: Beta passage follows it | the tide is late');
await until(() => page.evaluate((id) => document.activeElement.closest(`#mn-${id}, mark[data-mark="${id}"]`) !== null, beta), 'the undo took the keyboard off the mark');

// Deleted, brought back by the word that offers it, and gone once left.
await noted(beta).focus();
await page.keyboard.press('Delete');
await until(async () => !(await mark(beta)), 'a deleted thought is still drawn');
await undo.click();
await is(beta, 'thought: Beta passage follows it | the tide is late');
assert.equal((await stored(page, beta)).body, 'the tide is late');
await noted(beta).focus();
await page.keyboard.press('Delete');
await until(async () => !(await mark(beta)), 'a deleted thought is still drawn');
await reopen(page);
assert.equal(await mark(beta), undefined, 'a deleted thought came back with a reload');

// An undo that nothing answered is offered again, and so is a redo.
await choose(page, 'Delta passage stands in');
await page.keyboard.press('q');
await until(async () => (await drawn(page)).some((each) => each.text.startsWith('Delta')), 'the question is not drawn');
for (const drawnAfter of [false, true]) {
  await page.route('**/mark/*', (route) => route.abort());
  await undo.click();
  await page.locator('[data-mstatus-alert]').filter({ hasText: /\S/ }).waitFor();
  await page.unroute('**/mark/*');
  await undo.click();
  await until(async () => (await drawn(page)).some((each) => each.text.startsWith('Delta')) === drawnAfter, `a step tried again leaves the mark ${drawnAfter ? 'off' : 'on'} the page`);
}

// A highlight has no note, so what can be done with it stands over its words.
await page.locator(`mark[data-mark="${alpha}"]`).first().focus();
await page.click('.y-mbar[data-for] [data-act="delete"]');
await until(async () => !(await mark(alpha)), 'a highlight deleted by its own bar is still drawn');

// The field for the last words of the screen opens in view. Cancelling it keeps
// the highlight, and the way back takes it, once where it is pressed twice.
await page.evaluate(() => {
  const last = [...document.querySelectorAll('.y-prose p')].find((element) => element.textContent.includes('Omicron passage'));
  scrollBy({ top: last.getBoundingClientRect().top - innerHeight + 40, behavior: 'instant' });
});
await choose(page, 'Omicron passage is the last');
assert.ok(await page.evaluate(() => document.querySelector('[data-marks-toolbar]').getBoundingClientRect().bottom <= innerHeight), 'the toolbar is below the window');
const omicron = await begin(page, 'Omicron passage is the last');
assert.ok(await page.evaluate(() => document.querySelector('.y-mfield').getBoundingClientRect().bottom <= innerHeight), 'the field opens below the window');
// Nor is it under a phone's keyboard, which comes up after it.
await page.setViewportSize({ width: 1512, height: 560 });
await until(() => page.evaluate(() => document.querySelector('.y-mfield').getBoundingClientRect().bottom <= innerHeight), 'the field is under the keyboard');
await page.setViewportSize({ width: 1512, height: 1000 });
await page.click('.y-mfield__cancel');
await field(page).waitFor({ state: 'detached' });
await is(omicron, 'highlight: Omicron passage is the last | ');
await undo.dblclick();
await until(async () => !(await mark(omicron)), 'the highlight stays after its undo');
assert.equal(await undo.textContent(), '重做');

// A thought on a whole section thrown away with Cancel comes back.
await page.locator('[data-section-thought]').nth(2).evaluate((button) => button.click());
await field(page).waitFor();
assert.match(await field(page).getAttribute('aria-label'), /整節/);
await page.keyboard.type('a thought that is thrown away');
await page.waitForTimeout(900);
await page.click('.y-mfield__cancel');
await field(page).waitFor({ state: 'detached' });
const thrown = async () => (await drawn(page)).filter((each) => each.note === 'a thought that is thrown away').length;
assert.equal(await thrown(), 0);
await undo.click();
await until(async () => (await thrown()) === 1, 'the thought does not come back');

// Below a block of code, whose words the page holds in another shape, a mark
// taken away and put back is on its own words; a passage is named by its words
// whatever they hold.
const rho = await begin(page, 'Rho passage costs $& and');
await finish(page);
assert.ok((await page.locator(`mark[data-mark="${rho}"]`).first().getAttribute('aria-label')).includes('Rho passage costs $&'), 'the mark is not named by its words');
await page.locator(`mark[data-mark="${rho}"]`).first().focus();
await page.keyboard.press('Delete');
await until(async () => !(await mark(rho)), 'the mark is still drawn');
await undo.click();
await is(rho, 'highlight: Rho passage costs $& and | ');

// Reading on is choosing the next words with the pointer while a field is still
// open: it closes behind the reader, and the words stay chosen and in place, at
// the top of the page too, where there is nothing to scroll by.
for (const [width, typed, first, next] of [
  [1440, '', 'Theta passage opens the', 'opens the third section'],
  [1000, 'my own thought', 'Theta passage opens the', 'opens the third section'],
  [1000, '', 'Alpha passage opens', 'Delta passage stands in'],
]) {
  const top = first.startsWith('Alpha');
  const { page: reading } = await openMarks({ width, height: top ? 900 : 700 });
  const left = await begin(reading, first, typed);
  const place = () => reading.evaluate((words) => {
    const walker = document.createTreeWalker(document.querySelector('.y-article > .y-prose'), NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const at = walker.currentNode.data.indexOf(words);
      if (at < 0) continue;
      const range = document.createRange();
      range.setStart(walker.currentNode, at);
      range.setEnd(walker.currentNode, at + words.length);
      const { left, right, top, height } = range.getBoundingClientRect();
      return { left, right, y: top + height / 2 };
    }
    return null;
  }, next);
  if (!top) await reading.evaluate((by) => scrollBy({ top: by, behavior: 'instant' }), (await place()).y - 350);
  const from = await place();
  await reading.mouse.move(from.left + 1, from.y);
  await reading.mouse.down();
  await reading.waitForTimeout(150);
  await reading.mouse.move(from.right - 1, from.y, { steps: 8 });
  await reading.mouse.up();
  await field(reading).waitFor({ state: 'detached' });
  await reading.waitForTimeout(100);
  assert.equal(await reading.evaluate(() => String(getSelection())), next, `at ${width}px`);
  assert.ok(Math.abs((await place()).y - from.y) <= 1, `at ${width}px the chosen words moved as the field closed`);
  await reading.keyboard.press('q');
  await until(async () => (await drawn(reading)).some((each) => each.kind === 'question' && each.text === next), `at ${width}px q did not mark the words that were chosen`);
  await is(left, `${typed ? 'thought' : 'highlight'}: ${first} | ${typed}`, reading);
  await reading.context().close();
}

// A paragraph that has a note is chosen whole by a press of three, which ends
// where the note begins.
{
  const { page: reading } = await openMarks({ marks: [{ kind: 'thought', quote: 'Delta passage stands in', body: 'a note' }] });
  await reading.getByText('Epsilon passage ends it.').click({ clickCount: 3 });
  await reading.locator('[data-marks-toolbar]').waitFor();
  await reading.keyboard.press('q');
  await until(async () => (await drawn(reading)).some((each) => each.kind === 'question' && /^Delta passage.*Epsilon passage ends it\.$/.test(each.text)), 'the paragraph with a note is not marked whole');
  await reading.context().close();
}

// The words of an embedded note are marked in the section that embeds it.
await visit(page, '/notes/Notes/prose-type.md');
await choose(page, 'Beta body, with a footnote');
await page.keyboard.press('q');
await until(async () => (await drawn(page)).length === 1, 'the words of an embedded note are not marked');
const [embedded] = await drawn(page);
assert.equal((await stored(page, embedded.id)).anchor, '嵌入');
await elsewhere(page, embedded.id, null);

// A mark through the cells of a table leaves its columns where they were.
await visit(page, '/notes/Notes/tables-plates.md');
const columns = () => page.locator('.y-prose table').first().locator('th, td').evaluateAll((cells) => cells.map((cell) => Math.round(cell.getBoundingClientRect().left)));
const before = await columns();
await page.evaluate(() => {
  const [, , from, , to] = document.querySelectorAll('.y-prose table :is(th, td)');
  getSelection().setBaseAndExtent(from.firstChild, 0, to.firstChild, to.firstChild.data.length);
});
await page.locator('[data-marks-toolbar]').waitFor();
await page.keyboard.press('q');
await until(async () => (await drawn(page)).length === 1, 'the cells are not marked');
assert.deepEqual(await columns(), before);
await elsewhere(page, (await drawn(page))[0].id, null);

// The line above a closed question opens a field to answer in between the two;
// the answer stands with its section, and the keyboard goes back to the line.
await visit(page, '/notes/Notes/Reading%20flow.md');
const answer = page.locator('.y-predict [data-section-thought]').first();
await answer.click();
await field(page).waitFor();
assert.ok(await page.evaluate(() => {
  const at = (selector) => document.querySelector(selector).getBoundingClientRect();
  return at('.y-mfield').top >= at('.y-predict').bottom && at('.y-mfield').bottom <= at('.y-predict ~ details').top;
}), 'the field does not open between the line and the question');
await page.keyboard.type('my guess');
await finish(page);
assert.ok(await answer.evaluate((button) => document.activeElement === button), 'the keyboard does not go back to the question');
const guess = (await drawn(page)).find((each) => each.note === 'my guess');
assert.equal((await stored(page, guess.id)).anchor, await answer.getAttribute('data-section-anchor'));
await noted(guess.id).focus();
await page.keyboard.press('Delete');
await until(async () => !(await mark(guess.id)), 'the answer is still drawn');

// Words on both sides of the controls that read a lesson aloud are one passage,
// without the controls' own words.
await visit(page, '/notes/Writing/lessons/japanese/L01.md');
await page.evaluate(() => {
  const at = (words) => {
    const walker = document.createTreeWalker(document.querySelector('.y-article > .y-prose'), NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) if (walker.currentNode.data === words) return walker.currentNode;
  };
  getSelection().setBaseAndExtent(at('A is B'), 0, at('第一節'), 3);
});
await page.click('[data-mbar="question"]');
await until(async () => (await drawn(page)).some((each) => each.text.startsWith('A is B') && each.text.endsWith('第一節')), 'nothing is marked across the read-aloud controls');
await page.locator('[data-mstatus-act]').click();
await until(async () => !(await drawn(page)).length, 'the question stays after its undo');
await done('marks-make');
