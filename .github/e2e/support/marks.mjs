// What the probes of the reader's own marks share: choosing words, reading what
// the page draws, keeping a mark as another tab would, and starting over.
import { baseUrl, open, visit } from './open.mjs';

export const NOTE = '/notes/Notes/marks-on-page.md';

const drawnMarks = () => document.documentElement.dataset.marksLifted !== undefined;

// openMarks gives the note with no marks but those keep makes ahead of it.
export async function openMarks({ marks = [], width = 1512, height = 1000, cookies = {}, ...options } = {}) {
  const page = await open(NOTE, { width, height, cookies: { rail: 'collapsed', ...cookies }, ...options });
  await page.waitForFunction(drawnMarks);
  const { request } = page.context();
  for (const { id } of await drawn(page)) {
    const { seen } = await (await request.get(`${baseUrl}/mark/${id}`)).json();
    const gone = await request.delete(`${baseUrl}/mark/${id}`, { data: { seen } });
    if (!gone.ok()) throw new Error(`clearing a mark away answered ${gone.status()}`);
  }
  const kept = [];
  for (const mark of marks) kept.push(await keep(page, mark));
  await reopen(page);
  return { page, kept };
}

export async function reopen(page) {
  await visit(page, NOTE);
  await page.waitForFunction(drawnMarks);
}

// keep stores a mark without the page, as another tab does.
export async function keep(page, { kind, quote = '', body = '', before = '', after = '', anchor = '', path = 'Notes/marks-on-page.md' }) {
  const id = crypto.randomUUID().replaceAll('-', '');
  const response = await page.context().request.post(`${baseUrl}/mark`, { data: { id, kind, path, anchor, quote, before, after, body } });
  if (!response.ok()) throw new Error(`keeping a ${kind} answered ${response.status()}: ${await response.text()}`);
  return response.json();
}

// choose selects words of the note, as a drag across them does.
export async function choose(page, words) {
  const found = await page.evaluate((wanted) => {
    const walker = document.createTreeWalker(document.querySelector('.y-article > .y-prose'), NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const node = walker.currentNode;
      const at = node.data.indexOf(wanted);
      if (at < 0 || node.parentElement.closest('.y-mnote, .y-margin, .y-mfield, .y-mlayer, .y-mbar, .y-mstatus')) continue;
      const range = document.createRange();
      range.setStart(node, at);
      range.setEnd(node, at + wanted.length);
      getSelection().removeAllRanges();
      getSelection().addRange(range);
      return true;
    }
    return false;
  }, words);
  if (!found) throw new Error(`the page has no ${JSON.stringify(words)} to choose`);
  await page.locator('[data-marks-toolbar]').waitFor();
}

// drawn is what the page shows of each mark: the words marked, its state, and
// the words of its note.
export const drawn = (page) => page.evaluate(() => {
  const marks = new Map();
  const of = ({ kind, state }, id) => {
    if (!marks.has(id)) marks.set(id, { id, kind, state, text: '', note: null });
    return marks.get(id);
  };
  for (const piece of document.querySelectorAll('mark[data-mark]')) of(piece.dataset, piece.dataset.mark).text += piece.textContent;
  for (const note of document.querySelectorAll('.y-mnote[data-mnote]')) {
    const words = note.querySelector('.y-mnote__words:not(.y-mnote__words--quote)');
    of(note.dataset, note.dataset.mnote).note = words?.textContent || words?.dataset.text || '';
  }
  return [...marks.values()];
});

export const field = (page) => page.locator('.y-mfield textarea');

// begin opens the field over chosen words and answers the id of the mark made
// of them.
export async function begin(page, words, typed = '') {
  await choose(page, words);
  await page.keyboard.press('h');
  await field(page).waitFor();
  const id = await page.locator('.y-mfield').getAttribute('data-mfield');
  await page.keyboard.type(typed);
  return id;
}

export async function finish(page) {
  await field(page).focus();
  await page.keyboard.press('Control+Enter');
  await field(page).waitFor({ state: 'detached' });
}

// stored is the mark as the server keeps it, with nothing in it before it is kept.
export async function stored(page, id) {
  const response = await page.context().request.get(`${baseUrl}/mark/${id}`);
  return response.status() === 404 ? {} : response.json();
}

// elsewhere changes or deletes a mark as another tab does.
export async function elsewhere(page, id, change) {
  const { seen } = await stored(page, id);
  const { request } = page.context();
  const answer = await (change ? request.patch : request.delete).call(request, `${baseUrl}/mark/${id}`, { data: { seen, ...change } });
  if (!answer.ok()) throw new Error(`the other tab was answered ${answer.status()}`);
}

// until waits for what holds to answer true, and says what it came to where it
// never does.
export async function until(holds, message) {
  const deadline = Date.now() + 4000;
  for (;;) {
    if (await holds()) return;
    if (Date.now() > deadline) throw new Error(typeof message === 'function' ? await message() : message);
    await new Promise((resolve) => { setTimeout(resolve, 50); });
  }
}
