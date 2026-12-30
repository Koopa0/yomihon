// Behavior lock for taking back a change to a mark: the line on screen is about
// the last thing done, what it takes back can be done again so that no word the
// reader wrote is lost, and the keyboard is left on a mark and never on the page.
//
// Env: YOMIHON_BASE.
import { BASE, choose, defineProbe, drawn } from './support/marks-probe.mjs';

const SITES = ['the-line-is-the-last-step', 'an-undo-can-be-done-again', 'an-undo-keeps-the-keyboard', 'a-cancelled-question-stays-one', 'a-question-about-a-section-is-a-mark'];
const probe = defineProbe('marks-undo', SITES, {});
const { fire, runs } = probe;

const field = (page) => page.locator('.y-mfield textarea');
const line = (page) => page.locator('[data-marks-status]').innerText().then((text) => text.replace(/\s+/g, ' ').trim());
const says = (page, words) => page.waitForFunction((words) => document.querySelector('[data-marks-status]').textContent.includes(words), words, { timeout: 3000 }).catch(() => {});
const focused = (page) => page.evaluate(() => document.activeElement?.dataset.mnote ?? document.activeElement?.dataset.mark ?? document.activeElement?.tagName);
const kept = async (context, id) => (await context.request.get(`${BASE}/mark/${id}`)).json();

// The page as a reader who has marked nothing finds it.
async function fresh(open) {
  const at = await open();
  for (const { id } of await drawn(at.page)) {
    const { seen } = await kept(at.context, id);
    await at.context.request.delete(`${BASE}/mark/${id}`, { data: { seen } });
  }
  await at.page.reload({ waitUntil: 'load' });
  await at.page.waitForFunction(() => document.documentElement.dataset.marksLifted !== undefined, null, { timeout: 5000 });
  return at;
}

async function ask(page, words) {
  await choose(page, words);
  await page.keyboard.press('q');
  await says(page, '已標為疑問');
  return (await drawn(page)).find((mark) => mark.text.includes(words)).id;
}

async function write(page, id, words) {
  await page.locator(`#mn-${id}`).focus();
  await page.keyboard.press('Enter');
  await field(page).waitFor({ timeout: 3000 });
  await page.keyboard.type(words);
  await page.keyboard.press('Meta+Enter');
  await field(page).waitFor({ state: 'detached', timeout: 3000 });
}

await probe.run(async ({ open }) => {
  if (runs('the-line-is-the-last-step')) {
    const { page, context, close } = await fresh(open);
    const id = await ask(page, 'Alpha passage opens the first section');
    await write(page, id, 'why is it so');
    await says(page, '留下來了');
    if (!(await line(page)).startsWith('留下來了')) fire('the-line-is-the-last-step', `after words were written in a question the line says ${JSON.stringify(await line(page))}, want that they were kept`);
    await page.keyboard.press('r');
    await says(page, '已標為已解決');
    if (!(await line(page)).startsWith('已標為已解決')) fire('the-line-is-the-last-step', `after the question was resolved the line says ${JSON.stringify(await line(page))}`);
    await page.click('[data-mstatus-act]');
    await says(page, '已復原');
    const now = await kept(context, id);
    if (now.deleted || now.body !== 'why is it so' || now.kind !== 'question') fire('the-line-is-the-last-step', `after 復原 the question is ${JSON.stringify({ deleted: now.deleted, kind: now.kind, body: now.body })}, want it open again with its words`);
    await close();
  }

  if (runs('an-undo-can-be-done-again')) {
    const { page, context, close } = await fresh(open);
    const id = await ask(page, 'Beta passage follows it in the same paragraph');
    await write(page, id, 'words to keep');
    for (let i = 0; i < 2; i++) {
      await page.keyboard.press('Control+z');
      await page.waitForTimeout(400);
    }
    if (!(await kept(context, id)).deleted) fire('an-undo-can-be-done-again', 'two undos did not take back the words and the question');
    await page.click('[data-mstatus-act]');
    await says(page, '已標為疑問');
    if ((await kept(context, id)).deleted) fire('an-undo-can-be-done-again', 'a question that an undo took away did not come back by 重做');
    // The one change that made and filled a thought is taken back whole and
    // comes back whole.
    await page.locator('[data-section-thought]').first().evaluate((button) => button.click());
    await field(page).waitFor({ timeout: 3000 });
    await page.keyboard.type('a section');
    await page.waitForTimeout(700);
    await page.keyboard.type(' thought');
    await page.keyboard.press('Meta+Enter');
    await field(page).waitFor({ state: 'detached', timeout: 3000 });
    const thought = (await drawn(page)).find((mark) => mark.note?.words === 'a section thought');
    if (!thought) fire('an-undo-can-be-done-again', 'the section thought is not drawn with all its words');
    await page.keyboard.press('Control+z');
    await says(page, '已復原');
    if (!(await kept(context, thought.id)).deleted) fire('an-undo-can-be-done-again', 'an undo left the section thought that was just made');
    await page.click('[data-mstatus-act]');
    await says(page, '留下來了');
    const back = await kept(context, thought.id);
    if (back.deleted || back.body !== 'a section thought') fire('an-undo-can-be-done-again', `after 重做 the thought is ${JSON.stringify({ deleted: back.deleted, body: back.body })}`);
    await close();
  }

  if (runs('an-undo-keeps-the-keyboard')) {
    const { page, close } = await fresh(open);
    const id = await ask(page, 'Gamma passage closes the paragraph');
    await page.locator(`#mn-${id}`).focus();
    await page.keyboard.press('r');
    await says(page, '已標為已解決');
    await page.keyboard.press('Control+z');
    await says(page, '已復原');
    if ((await focused(page)) !== id) fire('an-undo-keeps-the-keyboard', `after a resolve was taken back the keyboard is on ${await focused(page)}, want the question`);
    await page.keyboard.press('Control+z');
    await page.waitForFunction((id) => !document.getElementById(`mn-${id}`), id, { timeout: 3000 }).catch(() => {});
    if ((await focused(page)) === 'BODY') fire('an-undo-keeps-the-keyboard', 'after the question was taken back the keyboard is on the page');
    await close();
  }

  if (runs('a-cancelled-question-stays-one')) {
    const { page, context, close } = await fresh(open);
    const id = await ask(page, 'Delta passage stands in a paragraph of its own');
    await page.locator(`#mn-${id}`).focus();
    await page.keyboard.press('Enter');
    await field(page).waitFor({ timeout: 3000 });
    await page.keyboard.type('half a question');
    await page.click('.y-mfield__cancel');
    await says(page, '已取消');
    let now = await kept(context, id);
    if (now.body) fire('a-cancelled-question-stays-one', `a cancelled field left ${JSON.stringify(now.body)} on the question`);
    await page.click('[data-mstatus-act]');
    await says(page, '已復原');
    now = await kept(context, id);
    if (now.kind !== 'question' || now.body !== 'half a question') fire('a-cancelled-question-stays-one', `after 復原 the mark is ${JSON.stringify({ kind: now.kind, body: now.body })}, want the question with what was typed`);
    await close();
  }

  if (runs('a-question-about-a-section-is-a-mark')) {
    const { page, close } = await fresh(open);
    const button = page.locator('[data-section-mark]').first();
    const anchor = await button.getAttribute('data-section-anchor');
    const note = page.locator(`.y-mnote[data-anchor="${anchor}"]`);
    const want = async (pressed, notes, when) => {
      await page.waitForFunction(({ anchor, pressed }) => document.querySelector(`[data-section-mark][data-section-anchor="${anchor}"]`).getAttribute('aria-pressed') === String(pressed), { anchor, pressed }, { timeout: 3000 }).catch(() => {});
      const is = { pressed: await button.getAttribute('aria-pressed'), notes: await note.count() };
      if (is.pressed !== String(pressed) || is.notes !== notes) fire('a-question-about-a-section-is-a-mark', `${when} the button is pressed=${is.pressed} beside ${is.notes} notes, want ${pressed} and ${notes}`);
    };
    await button.focus();
    await page.keyboard.press('Enter');
    await want(true, 1, 'after a press');
    await note.focus();
    await page.keyboard.press('r');
    await want(false, 1, 'after its question was resolved');
    await page.keyboard.press('Control+z');
    await want(true, 1, 'after the resolve was taken back');
    await button.focus();
    await page.keyboard.press('Enter');
    await want(false, 0, 'after a second press');
    if (!(await button.evaluate((control) => control === document.activeElement))) fire('a-question-about-a-section-is-a-mark', `the press moved the keyboard to ${await focused(page)}`);
    await page.click('[data-mstatus-act]');
    await want(true, 1, 'after the removal was taken back');
    await close();
  }
});
