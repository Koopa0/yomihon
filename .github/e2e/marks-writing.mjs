// Behavior lock for what the reader sees while they mark and write: one copy of
// the words, a text that stays where it was, and a line that is true of what was
// done.
//
// Env: YOMIHON_BASE.
import { choose, defineProbe, drawn } from './support/marks-probe.mjs';

const SITES = ['the-words-are-drawn-once', 'a-highlight-becomes-a-question', 'a-failure-says-what-failed', 'the-hidden-line-goes', 'a-drag-starts-on-the-first-letter', 'the-actions-stand-in-one-row', 'an-answer-is-written-at-its-question', 'the-foot-writes-about-the-note'];
const ASKS = '/notes/Notes/Reading%20flow.md';
const probe = defineProbe('marks-writing', SITES, {});
const { fire, runs } = probe;

const field = (page) => page.locator('.y-mfield textarea');
const line = (page) => page.locator('[data-marks-status]').innerText().then((text) => text.replace(/\s+/g, ' ').trim());

// standsAt is whether the thought with these words is drawn as one about a place.
const standsAt = (page, anchor, words) => page.evaluate(([anchor, words]) => [...document.querySelectorAll('.y-mnote[data-section]')].some((note) => note.dataset.anchor === anchor && (note.querySelector('.y-mnote__words')?.dataset.text ?? '').includes(words)), [anchor, words]);

async function highlight(page, words) {
  await choose(page, words);
  await page.keyboard.press('h');
  await field(page).waitFor({ timeout: 3000 });
  return page.evaluate(() => document.querySelector('.y-mfield').dataset.mfield);
}

await probe.run(async ({ open }) => {
  if (runs('the-words-are-drawn-once')) {
    const { page, close } = await open({ width: 1440 });
    const under = () => page.evaluate(() => document.getElementById('the-second-passage').getBoundingClientRect().top + scrollY);
    const before = await under();
    const id = await highlight(page, 'Epsilon passage ends it');
    await page.keyboard.type('written once');
    await page.waitForTimeout(800);
    if (await page.locator(`#mn-${id}`).isVisible()) fire('the-words-are-drawn-once', 'while the words are typed a second copy of them stands on the page');
    if (Math.abs((await under()) - before) > 1) fire('the-words-are-drawn-once', `writing in the margin moved the text by ${(await under()) - before}px`);
    await page.keyboard.press('Meta+Enter');
    await field(page).waitFor({ state: 'detached', timeout: 3000 });
    await page.waitForTimeout(200);
    if (!(await page.evaluate((id) => document.getElementById(`mn-${id}`).hasAttribute('data-lifted'), id))) fire('the-words-are-drawn-once', 'the finished thought stands in the text and not in the margin, where the page draws it when it is read again');
    await close();
  }

  if (runs('a-highlight-becomes-a-question')) {
    const { page, close } = await open();
    const words = 'Zeta passage is the first item';
    const id = await highlight(page, words);
    await page.keyboard.press('Escape');
    await field(page).waitFor({ state: 'detached', timeout: 3000 });
    await page.evaluate((id) => {
      const range = document.createRange();
      range.selectNodeContents(document.querySelector(`mark[data-mark="${id}"]`));
      getSelection().removeAllRanges();
      getSelection().addRange(range);
    }, id);
    await page.waitForSelector('[data-marks-toolbar]:not([hidden])', { timeout: 3000 });
    await page.click('[data-mbar="question"]');
    await page.waitForFunction((id) => document.querySelector(`mark[data-mark="${id}"]`)?.dataset.kind === 'question', id, { timeout: 3000 }).catch(() => {});
    const now = (await drawn(page)).find((mark) => mark.id === id);
    if (now?.kind !== 'question') fire('a-highlight-becomes-a-question', `a highlight marked as a question is a ${now?.kind} and the line says ${JSON.stringify(await line(page))}`);
    await close();
  }

  if (runs('a-failure-says-what-failed')) {
    const { page, close } = await open();
    await page.route('**/mark{,/*}', (route) => route.abort());
    await choose(page, 'Eta passage is the second item');
    await page.keyboard.press('h');
    await page.waitForFunction(() => document.querySelector('[data-mstatus-alert]').textContent !== '', null, { timeout: 3000 }).catch(() => {});
    const said = await line(page);
    if (!said.includes('yomihon 沒有回應') || said.includes('字')) fire('a-failure-says-what-failed', `a highlight that nothing answered says ${JSON.stringify(said)}, want that yomihon did not answer and nothing of words`);
    await close();
  }

  if (runs('the-hidden-line-goes')) {
    const { page, close } = await open();
    await page.keyboard.press('m');
    await page.keyboard.press('}');
    const said = await line(page);
    if (!said) fire('the-hidden-line-goes', 'going to the next mark while they are hidden says nothing');
    await page.keyboard.press('m');
    if (await line(page)) fire('the-hidden-line-goes', `the marks are shown again and the line still says ${JSON.stringify(await line(page))}`);
    await close();
  }

  if (runs('a-drag-starts-on-the-first-letter')) {
    const { page, close } = await open({ width: 1440 });
    const id = await highlight(page, 'Beta passage follows it');
    await page.keyboard.press('Escape');
    await field(page).waitFor({ state: 'detached', timeout: 3000 });
    await page.locator('h1').first().click();
    const box = await page.evaluate((id) => {
      const mark = document.querySelector(`mark[data-mark="${id}"]`);
      mark.scrollIntoView({ block: 'center' });
      const rect = mark.getClientRects()[0];
      return { left: rect.left, right: rect.right, y: rect.top + rect.height / 2 };
    }, id);
    await page.mouse.move(box.left + 2, box.y);
    await page.mouse.down();
    await page.mouse.move(box.left + 60, box.y, { steps: 4 });
    await page.mouse.move(box.right - 4, box.y, { steps: 4 });
    await page.mouse.up();
    const chosen = await page.evaluate(() => String(getSelection()));
    if (!chosen.startsWith('Beta')) fire('a-drag-starts-on-the-first-letter', `a drag over the highlight from its first letter chose ${JSON.stringify(chosen)}`);
    await page.mouse.click(box.left + 30, box.y);
    if (!(await page.evaluate((id) => document.activeElement?.dataset.mark === id, id))) fire('a-drag-starts-on-the-first-letter', 'a press on the highlight no longer puts the keyboard on it');
    await close();
  }

  if (runs('the-actions-stand-in-one-row')) {
    const { page, close } = await open({ width: 390, height: 844, touch: true });
    await choose(page, 'Iota passage ends it');
    await page.click('[data-mbar="question"]');
    await page.waitForFunction(() => [...document.querySelectorAll('mark[data-mark]')].some((mark) => mark.textContent.includes('Iota passage')), null, { timeout: 3000 });
    const { id } = (await drawn(page)).find((mark) => mark.text.includes('Iota passage'));
    const note = page.locator(`#mn-${id}`);
    await note.focus();
    const heights = () => note.evaluate((element) => [...element.querySelectorAll('.y-mnote__acts > .y-mnote__act, .y-mnote__more > summary')].map((control) => {
      const range = document.createRange();
      range.selectNodeContents(control);
      const rect = range.getBoundingClientRect();
      return Math.round(rect.top + rect.height / 2);
    }));
    for (const state of ['closed', 'open']) {
      if (state === 'open') await note.locator('.y-mnote__more > summary').click();
      const at = await heights();
      if (at.length < 3 || Math.max(...at) - Math.min(...at) > 2) fire('the-actions-stand-in-one-row', `with the rest ${state} the labels of a note's actions stand at ${at.join(', ')}px, want one row`);
    }
    await close();
  }

  if (runs('an-answer-is-written-at-its-question')) {
    const { page, close } = await open({ path: ASKS });
    const control = page.locator('.y-predict [data-section-thought]').first();
    if ((await control.count()) === 0) {
      fire('an-answer-is-written-at-its-question', 'the line above a closed question offers no field to answer in');
    } else {
      await control.click();
      await field(page).waitFor({ timeout: 3000 });
      const under = await page.evaluate(() => {
        const prompt = document.querySelector('.y-predict').getBoundingClientRect();
        const question = document.querySelector('.y-predict ~ details').getBoundingClientRect();
        const box = document.querySelector('.y-mfield').getBoundingClientRect();
        return box.top >= prompt.bottom && box.bottom <= question.top && box.left < prompt.right;
      });
      if (!under) fire('an-answer-is-written-at-its-question', 'the field does not open between the line and the question');
      await page.keyboard.type('my guess');
      await page.keyboard.press('Meta+Enter');
      await field(page).waitFor({ state: 'detached', timeout: 3000 });
      if (!(await control.evaluate((button) => document.activeElement === button))) fire('an-answer-is-written-at-its-question', 'the keyboard does not go back to the question that was answered');
      const anchor = await control.getAttribute('data-section-anchor');
      const kept = (await drawn(page)).filter((mark) => mark.note?.words === 'my guess');
      if (kept.length !== 1) fire('an-answer-is-written-at-its-question', `the answer is drawn ${kept.length} times, want once`);
      if (!(await standsAt(page, anchor, 'my guess'))) fire('an-answer-is-written-at-its-question', 'the answer does not stand with the section the question is in');
    }
    await close();
  }

  if (runs('the-foot-writes-about-the-note')) {
    const { page, close } = await open({ path: ASKS });
    const control = page.locator('.y-colophon [data-section-thought]');
    if ((await control.count()) !== 1) {
      fire('the-foot-writes-about-the-note', 'the foot of the note offers no field to write in');
    } else {
      await control.click();
      await field(page).waitFor({ timeout: 3000 });
      if (!(await field(page).evaluate((text) => { const box = text.getBoundingClientRect(); return box.top >= 0 && box.bottom <= innerHeight; }))) fire('the-foot-writes-about-the-note', 'the field opens where the reader cannot see it');
      await page.keyboard.type('about all of it');
      await page.keyboard.press('Meta+Enter');
      await field(page).waitFor({ state: 'detached', timeout: 3000 });
      if (!(await standsAt(page, '', 'about all of it'))) fire('the-foot-writes-about-the-note', 'the thought is not drawn as one about the note');
    }
    await close();
  }
});
