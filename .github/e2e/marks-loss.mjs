// Nothing the reader wrote is lost, written twice or written over: not when an
// answer is lost, not when another tab writes in the same mark, and not when the
// page is left with a send on its way.
import assert from 'node:assert/strict';

import { begin, choose, drawn, elsewhere, field, finish, keep, openMarks, reopen, stored, until } from './support/marks.mjs';
import { baseUrl, done } from './support/open.mjs';

const leave = (page) => page.evaluate(() => dispatchEvent(new Event('pagehide')));
const holds = (page, id, body) => until(async () => (await stored(page, id)).body === body, async () => `the server keeps ${JSON.stringify(await stored(page, id))}, want ${JSON.stringify(body)}`);
const sectionThought = async (page, nth) => {
  await page.locator('[data-section-thought]').nth(nth).evaluate((button) => button.click());
  await field(page).waitFor();
};
const saying = async (page, words) => (await drawn(page)).filter((each) => each.note === words).length;

// Sends made by the page, so that one that would not outlive it can be told.
const recordSends = (page) => page.addInitScript(() => {
  window.sends = [];
  const real = window.fetch;
  window.fetch = (url, init) => {
    window.sends.push({ method: init?.method ?? 'GET', url: String(url), keepalive: Boolean(init?.keepalive) });
    return real.call(window, url, init);
  };
});

// Leaving a page can skip compositionend. Keep the completed words still
// waiting for the typing pause, but leave the provisional input out.
{
  const { page, kept: [{ id }] } = await openMarks({ marks: [{ kind: 'thought', quote: 'Epsilon passage', body: '原文' }] });
  await page.locator(`#mn-${id}`).focus();
  await page.keyboard.press('Enter');
  await field(page).fill('已確定');
  const input = await page.context().newCDPSession(page);
  await input.send('Input.imeSetComposition', { text: 'ㄓㄨ', selectionStart: 2, selectionEnd: 2 });
  assert.equal(await field(page).inputValue(), '已確定ㄓㄨ');
  await page.goto(baseUrl);
  await holds(page, id, '已確定');
  await reopen(page);
  assert.equal(await saying(page, '已確定'), 1);
  await page.context().close();
}

// Returning to the original words is still an edit if the intervening
// autosave reached the server and only its answer was lost.
{
  const { page, kept: [{ id }] } = await openMarks({ marks: [{ kind: 'thought', quote: 'Epsilon passage', body: 'first words' }] });
  await page.locator(`#mn-${id}`).focus();
  await page.keyboard.press('Enter');
  await field(page).waitFor();
  await page.route('**/mark/*', async (route) => {
    assert.equal(route.request().method(), 'PATCH');
    assert.equal((await route.fetch()).status(), 200);
    return route.abort('connectionreset');
  }, { times: 1 });
  await field(page).fill('second words');
  await page.locator('.y-mfield__retry').waitFor();
  assert.equal((await stored(page, id)).body, 'second words');
  await field(page).fill('first words');
  await finish(page);
  assert.equal((await stored(page, id)).body, 'first words');
  await reopen(page);
  assert.equal(await saying(page, 'first words'), 1);
  await page.context().close();
}

// A question can become a highlight only while it has no words of its own.
{
  const { page, kept: [{ id }] } = await openMarks({ marks: [{ kind: 'question', quote: 'Epsilon passage' }] });
  const note = page.locator(`#mn-${id}`);
  await note.locator('summary').click();
  await elsewhere(page, id, { body: 'from another tab' });
  await note.locator('[data-act="highlight"]').click();
  await until(async () => (await page.locator('[data-mstatus-alert]').textContent()) !== '', 'the refused conversion was not reported');
  assert.equal(await saying(page, 'from another tab'), 1);
  await reopen(page);
  assert.equal((await stored(page, id)).kind, 'question');
  assert.equal(await saying(page, 'from another tab'), 1);
  await page.context().close();
}

// An answer that is lost: the mark is made once, and nobody is told it failed.
{
  const { page } = await openMarks();
  let lost = 0;
  await page.route('**/mark', async (route) => {
    if (route.request().method() !== 'POST' || lost > 0) return route.fallback();
    lost += 1;
    await route.fetch();
    return route.abort('connectionreset');
  });
  await choose(page, 'Delta passage stands in');
  await page.keyboard.press('q');
  await until(async () => (await drawn(page)).length === 1, 'a mark whose answer was lost is not drawn');
  assert.equal(await page.locator('[data-mstatus-alert]').textContent(), '');
  await reopen(page);
  assert.equal((await drawn(page)).length, 1, 'the marks after a reload');

  // Lost once more, and the look for it lost too: asked for again it is still
  // the same thought.
  lost = 0;
  await page.route('**/mark/*', (route) => (route.request().method() === 'GET' && lost === 1 ? route.abort() : route.fallback()));
  await sectionThought(page, 1);
  await page.keyboard.type('asked for twice');
  await page.locator('.y-mfield__said').waitFor();
  await page.unroute('**/mark/*');
  await page.locator('.y-mfield__retry').click();
  await page.waitForTimeout(500);
  await finish(page);
  await reopen(page);
  assert.equal(lost, 1);
  assert.equal(await saying(page, 'asked for twice'), 1, 'thoughts after an answer lost and a second try');
  await page.context().close();
}

// A field left while its first send is on its way sends one thought.
{
  const { page } = await openMarks();
  let posts = 0;
  await page.route('**/mark', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    posts += 1;
    await new Promise((resolve) => { setTimeout(resolve, 600); });
    return route.fallback();
  });
  await sectionThought(page, 0);
  await page.keyboard.type('left in a hurry');
  await page.evaluate(() => document.activeElement.blur());
  await field(page).waitFor({ state: 'detached' });
  await page.waitForTimeout(800);
  assert.equal(posts, 1);
  await reopen(page);
  assert.equal(await saying(page, 'left in a hurry'), 1);
  await page.context().close();
}

// Another tab changed the mark, though not its words: this page's words go in
// over that change and keep it, with nothing said.
{
  const { page, kept: [{ id }] } = await openMarks({ marks: [{ kind: 'question', quote: 'Epsilon passage', body: 'first words' }] });
  await page.locator(`#mn-${id}`).focus();
  await page.keyboard.press('Enter');
  await field(page).waitFor();
  await elsewhere(page, id, { resolved: true });
  await page.keyboard.press('Control+End');
  await page.keyboard.type(' and more');
  await holds(page, id, 'first words and more');
  assert.equal(await page.locator('.y-mfield__said').isVisible(), false, 'a send made again quietly is told as a failure');
  await finish(page);
  await page.locator(`#mn-${id}[data-state="resolved"]`).waitFor();
  assert.equal(await page.locator('[data-mstatus-alert]').textContent(), '');

  // The same where that tab made a question of a thought.
  const turned = await begin(page, 'Zeta passage is the first item', 'a thought');
  await holds(page, turned, 'a thought');
  await elsewhere(page, turned, { kind: 'question' });
  await page.keyboard.type(' that is asked now');
  await holds(page, turned, 'a thought that is asked now');
  assert.equal((await stored(page, turned)).kind, 'question', 'the words turned the question back into a thought');
  await finish(page);

  // Another tab wrote other words. They are shown, and stay, until the reader
  // chooses their own; and can be had back.
  await page.locator(`#mn-${id}`).focus();
  await page.keyboard.press('Enter');
  await field(page).waitFor();
  await elsewhere(page, id, { body: 'from the other tab' });
  await page.keyboard.press('Control+End');
  await page.keyboard.type(' of mine');
  await page.locator('.y-mfield__theirs').waitFor();
  assert.equal(await page.locator('.y-mfield__theirs').textContent(), 'from the other tab');
  assert.equal(await field(page).inputValue(), 'first words and more of mine');
  assert.equal((await stored(page, id)).body, 'from the other tab');
  await page.locator('.y-mfield__said button').first().click();
  await field(page).waitFor({ state: 'detached' });
  await holds(page, id, 'first words and more of mine');
  await page.locator('[data-mstatus-act]').click();
  await holds(page, id, 'from the other tab');

  // A step is taken back only from where it left the mark.
  await page.locator(`#mn-${id}`).focus();
  await page.keyboard.press('r');
  await until(async () => page.locator(`#mn-${id}[data-state="question"]`).count(), 'the question is not asked again');
  await elsewhere(page, id, { body: 'written after the step' });
  await page.keyboard.press('Control+z');
  await page.waitForTimeout(500);
  assert.equal((await stored(page, id)).body, 'written after the step', 'the undo wrote over another tab');
  await reopen(page);
  assert.equal(await page.locator(`#mn-${id}`).getAttribute('data-state'), 'question', 'the undo went through over another tab');

  // Deleted here, put back and deleted again in another tab, the mark looks as
  // this page left it: that deletion is still not this page's to take back.
  await page.locator(`#mn-${id} [data-act="delete"]`).evaluate((button) => button.click());
  await until(async () => (await stored(page, id)).deleted, 'the mark is not deleted');
  for (const again of ['put', 'delete']) {
    const { seen } = await stored(page, id);
    const answer = await page.context().request[again](`${baseUrl}/mark/${id}`, { data: { seen } });
    assert.ok(answer.ok(), `the other tab's ${again} was answered ${answer.status()}`);
  }
  await page.keyboard.press('Control+z');
  await page.waitForTimeout(500);
  assert.equal((await stored(page, id)).deleted, true, "the undo took back another tab's deletion");
  await page.context().close();
}

// Deleted elsewhere while the reader writes in it: the mark comes back with
// every word. Taken back in here, from its own field, it stays deleted.
{
  const { page } = await openMarks();
  const id = await begin(page, 'Nu passage opens the third section', 'kept words');
  await holds(page, id, 'kept words');
  await elsewhere(page, id);
  await page.keyboard.type(' and more');
  await page.waitForTimeout(900);
  await finish(page);
  await holds(page, id, 'kept words and more');
  await reopen(page);
  assert.equal((await drawn(page)).find((each) => each.id === id)?.text, 'Nu passage opens the third section');

  const own = await begin(page, 'Iota passage ends it');
  await page.keyboard.press('Tab');
  await page.keyboard.press('Control+z');
  await field(page).waitFor({ state: 'detached' });
  await page.waitForTimeout(600);
  assert.equal((await stored(page, own)).deleted, true, 'a mark taken back from its own field came back');
  await page.context().close();
}

// The page is left with a send on its way: the last words go at once, by a
// request that outlives the page, and the earlier one never lands on top.
{
  const { page } = await openMarks();
  await recordSends(page);
  await reopen(page);
  const id = await begin(page, 'Xi passage is a short one', 'one');
  await holds(page, id, 'one');
  let release;
  const held = new Promise((resolve) => { release = resolve; });
  let patches = 0;
  await page.route('**/mark/*', async (route) => {
    if (route.request().method() !== 'PATCH') return route.fallback();
    patches += 1;
    if (patches === 1) await held;
    return route.fallback();
  });
  await page.keyboard.type(' two');
  await until(() => patches === 1, 'nothing was sent');
  await page.keyboard.type(' three');
  await leave(page);
  await holds(page, id, 'one two three');
  assert.equal(await page.evaluate(() => window.sends.filter((send) => send.method === 'PATCH').at(-1).keepalive), true, 'the last send does not outlive the page');
  await elsewhere(page, id, { kind: 'question' });
  release();
  await page.waitForTimeout(1500);
  assert.equal((await stored(page, id)).body, 'one two three', 'an earlier send was made again over a later one');
  await page.unroute('**/mark/*');

  // Left while the thought is still being made.
  await reopen(page);
  let made;
  const making = new Promise((resolve) => { made = resolve; });
  const posts = [];
  await page.route('**/mark', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    posts.push(route.request().postDataJSON());
    if (posts.length === 1) await making;
    return route.fallback();
  });
  await sectionThought(page, 1);
  await page.keyboard.type('first');
  await until(() => posts.length === 1, 'nothing was sent');
  await page.keyboard.type(' and the rest');
  await leave(page);
  await until(() => posts.length > 1, 'the rest waits for the first send');
  assert.equal(posts[1].id, posts[0].id);
  await holds(page, posts[0].id, 'first and the rest');
  assert.equal(await page.evaluate(() => window.sends.filter((send) => send.method === 'POST').at(-1).keepalive), true, 'the last send does not outlive the page');
  made();
  await page.waitForTimeout(500);
  await page.unroute('**/mark');

  // Left when the server has made the thought and only its answer is on the way.
  await reopen(page);
  let answered;
  const answering = new Promise((resolve) => { answered = resolve; });
  posts.length = 0;
  await page.route('**/mark', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    posts.push(route.request().postDataJSON());
    const first = posts.length === 1;
    const response = await route.fetch();
    if (first) await answering;
    return route.fulfill({ response });
  });
  await sectionThought(page, 2);
  await page.keyboard.type('made first');
  await until(() => posts.length === 1, 'nothing was sent');
  await holds(page, posts[0].id, 'made first');
  await page.keyboard.type(' and then more');
  await leave(page);
  await holds(page, posts[0].id, 'made first and then more');
  answered();
  await page.waitForTimeout(500);
  await page.unroute('**/mark');

  // Left with a mark that turns out to be deleted elsewhere: the look, the
  // bringing back and the words all outlive the page.
  await reopen(page);
  const gone = await begin(page, 'Pi passage stands under', 'kept');
  await holds(page, gone, 'kept');
  await elsewhere(page, gone);
  await page.keyboard.type(' and left');
  const before = await page.evaluate(() => window.sends.length);
  await leave(page);
  await holds(page, gone, 'kept and left');
  assert.equal((await stored(page, gone)).deleted ?? false, false);
  const road = await page.evaluate((from) => window.sends.slice(from), before);
  assert.ok(road.length >= 3 && road.every((send) => send.keepalive), `a request on the way does not outlive the page: ${JSON.stringify(road)}`);
  await page.context().close();
}

// What was not kept is said where the reader writes, at once, without what the
// server says to itself; and words past what a mark can hold are told apart.
{
  const { page } = await openMarks();
  const said = page.locator('.y-mfield__said');
  await page.route('**/mark/*', (route) => (route.request().method() === 'PATCH' ? route.fulfill({ status: 500, body: 'disk /var is full' }) : route.fallback()));
  await begin(page, 'Zeta passage is the first item', 'a thought that is refused');
  await said.waitFor();
  const refused = await said.textContent();
  assert.equal(await said.getAttribute('role'), 'alert');
  assert.ok(!refused.includes('disk'), refused);
  // Done does not take them off the page, and the browser asks before it does.
  await page.keyboard.press('Control+Enter');
  await page.waitForTimeout(300);
  assert.equal(await field(page).inputValue(), 'a thought that is refused');
  assert.equal(await page.evaluate(() => dispatchEvent(new Event('beforeunload', { cancelable: true }))), false, 'the page closes over words that were not kept without a word');
  await page.unroute('**/mark/*');
  await field(page).fill('a'.repeat(40 * 1024));
  await until(async () => (await said.textContent()).includes('太長'), async () => `words that are too long are told ${JSON.stringify(await said.textContent())}`);
  await page.context().close();
}

// Back shows the page the browser stored before the marks were made, and a page
// shown again may be older than another tab's mark. Both draw what is kept now
// without moving what the reader has before them.
{
  const { page } = await openMarks({ width: 390, height: 844 });
  const id = await begin(page, 'Alpha passage opens', 'a thought that takes a line or two of the page');
  await finish(page);
  const heading = () => page.evaluate(() => Math.round(document.getElementById('the-third-passage').getBoundingClientRect().top));
  await page.evaluate(() => scrollBy({ top: document.getElementById('the-third-passage').getBoundingClientRect().top - 100, behavior: 'instant' }));
  const left = await heading();
  await page.goto(`${baseUrl}/marks`);
  await page.goBack();
  await until(async () => (await drawn(page)).find((each) => each.id === id)?.note, 'the thought is not drawn after Back');
  await page.waitForTimeout(300);
  assert.ok(Math.abs((await heading()) - left) <= 1, `the heading left at ${left} stands at ${await heading()} after Back`);
  const other = await keep(page, { kind: 'question', quote: 'Gamma passage closes' });
  await page.evaluate(() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })));
  await until(async () => (await drawn(page)).some((each) => each.id === other.id), 'another tab\'s mark is not drawn when the page is shown again');
  assert.ok(Math.abs((await heading()) - left) <= 1, `a mark drawn above the reader moved the heading from ${left} to ${await heading()}`);
  // Another tab writes a thought on a section again.
  const about = await keep(page, { kind: 'thought', anchor: 'the-third-passage', body: 'the first words' });
  const shown = async (words) => {
    await page.evaluate(() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })));
    await until(async () => (await drawn(page)).find((each) => each.id === about.id)?.note === words, `the thought on the section does not say ${words}`);
  };
  await shown('the first words');
  await page.context().request.patch(`${baseUrl}/mark/${about.id}`, { data: { seen: about.seen, kind: 'thought', body: 'the second words' } });
  await shown('the second words');
  // A page loaded again in the middle of a thought draws what was typed.
  const typed = await begin(page, 'Delta passage stands in', 'typed as the page went');
  await page.reload();
  await until(async () => (await drawn(page)).find((each) => each.id === typed)?.note === 'typed as the page went', 'the words typed before the reload are not drawn');
}
await done('marks-loss');
