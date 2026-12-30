// Behavior lock for the page that lists the reader's marks, and for copying.
//
// The Go tests own which marks the page lists and what a copy of each says. What
// only a browser shows is that pressing a row's words changes that mark, that the
// line which says so takes it back, that the keyboard is left on a row and not on
// nothing, that a row leads to its passage clear of the header, and that the text
// the server wrote out is what the clipboard holds, a passage of code with its
// lines and indentation.
//
// Env: YOMIHON_BASE and MUTATE. MUTATE=list prints every watched regression.
import { BASE, defineProbe, keepByHand } from './support/marks-probe.mjs';

const SITES = ['a-row-changes-its-mark', 'words-not-seen-are-not-deleted', 'a-row-leaves-the-keyboard-somewhere', 'a-row-leads-to-its-passage', 'the-clipboard-holds-the-copy', 'a-selection-is-copied'];

const script = (needle, replacement, site, file = 'marks-list.js') => ({ site, script: { file, needle, replacement } });
const MODES = {
  // The change is made and the page goes on showing what was.
  'the-list-is-not-asked-again': script('region.replaceChildren(...list.childNodes);', '', 'a-row-changes-its-mark'),
  // The line says a deleted mark is back and it is not.
  'undo-asks-for-nothing': script('const result = await change(entry.method, entry.id, entry.patch).catch(() => ({ status: 0 }));', 'const result = { ok: true };', 'a-row-changes-its-mark'),
  // The row the keyboard was on is gone and nothing takes its place.
  'focus-falls-to-the-page': script('focusRow(rowOf(id) ?? left[Math.min(at, left.length - 1)]);', '', 'a-row-leaves-the-keyboard-somewhere'),
  // The passage arrives under the header.
  'passage-under-the-header': { site: 'a-row-leads-to-its-passage', css: 'mark[data-mark] { scroll-margin-top: 0 !important; }' },
  // The page says it copied and hands the clipboard nothing.
  'nothing-is-copied': script("[new ClipboardItem({ 'text/plain': text.then", "[new ClipboardItem({ 'text/plain': Promise.resolve('').then", 'the-clipboard-holds-the-copy', 'marks-send.js'),
  // A passage of code is copied as one line.
  'code-loses-its-lines': script('  if (code) return text;\n', '  if (code) return squeeze(text);\n', 'a-selection-is-copied', 'marks-text.js'),
};

const probe = defineProbe('marks-list', SITES, MODES);

await probe.run(async ({ open }) => {
  const { page, context, close } = await open({ path: '/marks', settle: false });
  await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: BASE });
  const clipboard = () => page.evaluate(() => navigator.clipboard.readText());
  const made = [];
  const row = (id) => page.locator(`[data-mark-row="${id}"]`);
  const settled = async (site, what, check) => {
    try {
      await check();
    } catch {
      probe.fire(site, what);
    }
  };
  try {
    const first = await keepByHand(context, { kind: 'highlight', anchor: 'the-first-passage', quote: 'Alpha passage opens' });
    const second = await keepByHand(context, { kind: 'question', anchor: 'the-second-passage', quote: 'Theta passage opens', body: 'which one?' });
    made.push(first.id, second.id);
    await page.reload({ waitUntil: 'load' });

    if (probe.runs('a-row-changes-its-mark') || probe.runs('a-row-leaves-the-keyboard-somewhere')) {
      const site = 'a-row-changes-its-mark';
      await row(second.id).hover();
      await row(second.id).locator('[data-mark-act="resolve"]').click();
      await settled(site, 'resolving a question left its row a question', () => page.waitForSelector(`[data-mark-row="${second.id}"][data-mark-kind="resolved"]`, { timeout: 3000 }));
      await page.keyboard.press('Control+z');
      await settled(site, 'the undo key left the question resolved', () => page.waitForSelector(`[data-mark-row="${second.id}"][data-mark-kind="question"]`, { timeout: 3000 }));
      await row(second.id).hover();
      await row(second.id).locator('[data-mark-act="delete"]').click();
      await settled(site, 'deleting a mark left its row', () => row(second.id).waitFor({ state: 'detached', timeout: 3000 }));
      if (probe.runs('a-row-leaves-the-keyboard-somewhere')) {
        await settled('a-row-leaves-the-keyboard-somewhere', 'after a delete the keyboard is on no row', () => page.waitForFunction(() => document.activeElement?.closest('[data-mark-row]'), null, { timeout: 1500 }));
      }
      await page.locator('[data-mstatus-act]').click();
      await settled(site, 'the word that brings a mark back brought nothing back', () => row(second.id).waitFor({ state: 'attached', timeout: 3000 }));
    }

    // The row still shows the words of before another page rewrote them: the delete
    // is not made, and the row shows what is there.
    if (probe.runs('words-not-seen-are-not-deleted')) {
      const kept = async () => (await context.request.get(`${BASE}/mark/${second.id}`)).json();
      const other = await context.request.patch(`${BASE}/mark/${second.id}`, { data: { seen: (await kept()).seen, body: 'from the other page' } });
      if (other.status() !== 200) probe.broken(`the other page's change answered ${other.status()}, want 200`);
      await row(second.id).hover();
      await row(second.id).locator('[data-mark-act="delete"]').click();
      await page.waitForTimeout(500);
      const now = await kept();
      const shown = await row(second.id).locator('.y-openitem__words').textContent({ timeout: 1000 }).catch(() => null);
      if (now.deleted || shown !== 'from the other page') probe.fire('words-not-seen-are-not-deleted', `deleting a row whose words another page has rewritten leaves the mark ${now.deleted ? 'deleted' : 'there'} and the row saying ${JSON.stringify(shown)}`);
    }

    if (probe.runs('the-clipboard-holds-the-copy')) {
      const site = 'the-clipboard-holds-the-copy';
      for (const [what, address, press] of [
        ['a mark', `/mark/${second.id}/copy`, async () => { await row(second.id).hover(); await row(second.id).locator('[data-mark-act="copy"]').click(); }],
        ['the list', '/marks/copy', () => page.locator('[data-marks-copy]').click()],
      ]) {
        const want = await (await context.request.get(BASE + address)).text();
        await press();
        await page.waitForSelector('[data-marks-status]:not([data-idle])', { timeout: 3000 });
        await page.waitForTimeout(200);
        const got = await clipboard();
        if (got !== want) probe.fire(site, `after copying ${what} the clipboard holds ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
      }
    }

    if (probe.runs('a-row-leads-to-its-passage')) {
      await row(second.id).locator('a.y-openitem__name').click();
      await page.waitForURL((url) => url.hash === `#mark-${second.id}`);
      await page.waitForTimeout(300);
      const at = await page.evaluate((id) => ({
        top: document.getElementById(`mark-${id}`)?.getBoundingClientRect().top ?? null,
        header: document.querySelector('.y-shell2__header, header')?.getBoundingClientRect().bottom ?? 0,
        height: innerHeight,
      }), second.id);
      if (at.top === null || at.top < at.header || at.top > at.height) probe.fire('a-row-leads-to-its-passage', `the passage arrives at ${at.top}, want it between the header at ${at.header} and ${at.height}`);
    }

    if (probe.runs('a-selection-is-copied')) {
      const site = 'a-selection-is-copied';
      await page.goto(`${BASE}/notes/Notes/code-copy.md`, { waitUntil: 'load' });
      const code = await page.evaluate(() => {
        const pre = [...document.querySelectorAll('.y-prose pre')].find((one) => one.textContent.includes('\n'));
        const range = document.createRange();
        range.selectNodeContents(pre);
        getSelection().removeAllRanges();
        getSelection().addRange(range);
        return pre.textContent.replace(/^\n+|\n+$/g, '');
      });
      await page.waitForSelector('[data-marks-toolbar]:not([hidden])', { timeout: 3000 });
      await page.keyboard.press('c');
      await page.waitForSelector('[data-marks-status]:not([data-idle])', { timeout: 3000 });
      await page.waitForTimeout(200);
      const got = await clipboard();
      const lines = code.split('\n').map((line) => (line === '' ? '>' : `> ${line}`)).join('\n');
      if (!got.includes(lines) || !got.includes('](Notes/code-copy.md)')) probe.fire(site, `the clipboard holds ${JSON.stringify(got)}, want the lines of the code and the note they are in`);
    }
  } finally {
    for (const id of made) {
      const read = await context.request.get(`${BASE}/mark/${id}`);
      if (read.ok()) await context.request.delete(`${BASE}/mark/${id}`, { data: { seen: (await read.json()).seen } });
    }
    await close();
  }
});
