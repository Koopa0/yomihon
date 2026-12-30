// Behavior lock for what the reader sees while they mark and write: one copy of
// the words, a text that stays where it was, and a line that is true of what was
// done.
//
// Env: YOMIHON_BASE.
import { choose, clear, defineProbe, drawn, keepByHand } from './support/marks-probe.mjs';

const SITES = ['the-words-are-drawn-once', 'a-highlight-becomes-a-question', 'a-failure-says-what-failed', 'the-hidden-line-goes', 'a-drag-starts-on-the-first-letter', 'the-actions-stand-in-one-row', 'an-answer-is-written-at-its-question', 'the-foot-writes-about-the-note', 'a-field-is-left-by-choosing-the-next-words', 'marking-moves-no-text', 'a-highlight-is-taken-back-from-its-field', 'a-folds-title-is-written-about', 'a-failed-step-can-be-taken-again', 'a-page-come-back-to-shows-its-marks'];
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

  // Reading on is choosing the next words with the pointer while the last field is
  // still open. It closes behind the reader: what they choose stays chosen and
  // where it was, the mark it was open for is as they left it, and the next mark
  // is made of the words they chose. In the text the field takes room: some way
  // down, closing it is made up for by scrolling, and at the top of the page the
  // room is kept until it has been scrolled past.
  if (runs('a-field-is-left-by-choosing-the-next-words')) {
    for (const [width, start, next, top] of [
      [1440, 'Theta passage opens the', 'opens the third section', false],
      [1000, 'Theta passage opens the', 'opens the third section', false],
      [1000, 'Alpha passage opens', 'Delta passage stands in', true],
    ]) {
      for (const written of ['', 'my own thought']) {
        const { page, close } = await open({ width, height: top ? 900 : 700 });
        await clear(page);
        const first = await highlight(page, start);
        await page.keyboard.type(written);
        const place = () => page.evaluate((words) => {
          const walker = document.createTreeWalker(document.querySelector('.y-article > .y-prose'), NodeFilter.SHOW_TEXT);
          for (let node = walker.nextNode(); node; node = walker.nextNode()) {
            const at = node.data.indexOf(words);
            if (at < 0) continue;
            const range = document.createRange();
            range.setStart(node, at);
            range.setEnd(node, at + words.length);
            const rect = range.getBoundingClientRect();
            return { left: rect.left, right: rect.right, y: rect.top + rect.height / 2 };
          }
          return null;
        }, next);
        if (!top) await page.evaluate((by) => scrollBy({ top: by, behavior: 'instant' }), (await place()).y - 350);
        const from = await place();
        await page.mouse.move(from.left + 1, from.y);
        await page.mouse.down();
        await page.waitForTimeout(150);
        await page.mouse.move(from.right - 1, from.y, { steps: 8 });
        await page.mouse.up();
        await field(page).waitFor({ state: 'detached', timeout: 3000 });
        await page.waitForTimeout(100);
        const chosen = await page.evaluate(() => String(getSelection()));
        const how = `at ${width}px${top ? ' at the top of the page' : ''}, with ${JSON.stringify(written)} written`;
        if (chosen !== next) fire('a-field-is-left-by-choosing-the-next-words', `${how}, dragging across ${JSON.stringify(next)} chose ${JSON.stringify(chosen)}`);
        if (Math.abs((await place()).y - from.y) > 1) fire('a-field-is-left-by-choosing-the-next-words', `${how}, the words that were chosen moved ${(await place()).y - from.y}px as the field closed`);
        if (!(await page.locator('[data-marks-toolbar]').isVisible())) fire('a-field-is-left-by-choosing-the-next-words', `${how}, the toolbar went with the field`);
        else await page.keyboard.press('q');
        await page.waitForTimeout(400);
        const marks = await drawn(page);
        const left = marks.find((mark) => mark.id === first);
        if (!marks.some((mark) => mark.kind === 'question' && mark.text === next)) fire('a-field-is-left-by-choosing-the-next-words', `${how}, q marked ${JSON.stringify(marks.filter((mark) => mark.kind === 'question').map((mark) => mark.text))}, want the words that were chosen`);
        if (left?.kind !== (written ? 'thought' : 'highlight') || (left.note?.words ?? '') !== written) fire('a-field-is-left-by-choosing-the-next-words', `${how}, the mark the field was open for is now ${JSON.stringify(left)}`);
        if (top) {
          await page.evaluate(() => scrollTo({ top: document.documentElement.scrollHeight, behavior: 'instant' }));
          const kept = await page.waitForFunction(() => !document.querySelector('.y-mroom'), null, { timeout: 2000 }).then(() => false, () => true);
          if (kept) fire('a-field-is-left-by-choosing-the-next-words', `${how}, the room the field left is still kept once the reader has gone past it`);
        }
        await clear(page);
        await close();
      }
    }
  }

  // Where there is a margin to write in, neither choosing words nor marking them
  // moves any of the text: the first letters of every block are chosen, marked and
  // given back in turn.
  if (runs('marking-moves-no-text')) {
    for (const path of ['/notes/Notes/prose-type.md', '/notes/Notes/Audit%20cross%20block.md']) {
      const { page, close } = await open({ path, width: 1440 });
      await clear(page);
      const moved = await page.evaluate(async () => {
        const APART = '.y-mnote, .y-margin, .y-mfield, .y-mbar, .y-mstatus, .y-mlayer, .y-codecopy, .y-predict, rt, rp';
        const wait = (time) => new Promise((done) => { setTimeout(done, time); });
        const own = (selector) => [...document.querySelectorAll(selector)].filter((element) => !element.closest(APART) && element.checkVisibility());
        const top = (element) => element.getBoundingClientRect().top + scrollY;
        const text = own('.y-prose :is(p, li, pre, h2, h3, h4, th, td, summary, blockquote, table)').map((element) => [element, top(element)]);
        const out = [];
        for (const [block] of text) {
          const walker = document.createTreeWalker(block, NodeFilter.SHOW_TEXT);
          let node = walker.nextNode();
          while (node && (node.data.trim().length < 2 || node.parentElement.closest(APART))) node = walker.nextNode();
          if (!node) continue;
          const at = node.data.search(/\S/);
          getSelection().setBaseAndExtent(node, at, node, at + 2);
          await wait(40);
          const look = (when) => {
            const other = text.find(([element, was]) => Math.abs(top(element) - was) > 0.6);
            if (other) out.push(`${when} ${JSON.stringify(block.textContent.trim().slice(0, 10))} moves ${JSON.stringify(other[0].textContent.trim().slice(0, 10))} ${Math.round(top(other[0]) - other[1])}px`);
          };
          look('choosing');
          const ask = document.querySelector('[data-mbar="question"]');
          if (ask.closest('[hidden]')) continue;
          ask.click();
          await wait(120);
          look('marking');
          const back = document.querySelector('[data-mstatus-act]');
          if (!back.hidden) back.click();
          await wait(120);
        }
        return out;
      });
      if (moved.length > 0) fire('marking-moves-no-text', moved.slice(0, 3).join('; '));
      await close();
    }
  }

  // A highlight opens a field that nothing has to be written in, in view also
  // where the words are the last on the screen. Cancelling it leaves the highlight,
  // says so, and offers the way back from it, which a double press takes once.
  if (runs('a-highlight-is-taken-back-from-its-field')) {
    const { page, close } = await open();
    await clear(page);
    await page.evaluate(() => {
      const last = [...document.querySelectorAll('.y-prose p')].find((element) => element.textContent.includes('Omicron passage'));
      scrollBy({ top: last.getBoundingClientRect().top - innerHeight + 40, behavior: 'instant' });
    });
    const id = await highlight(page, 'Omicron passage is the last');
    const below = await page.evaluate(() => Math.round(document.querySelector('.y-mfield').getBoundingClientRect().bottom - innerHeight));
    if (below > 0) fire('a-highlight-is-taken-back-from-its-field', `the field for the last words on the screen stands ${below}px below it`);
    await page.click('.y-mfield__cancel');
    await field(page).waitFor({ state: 'detached', timeout: 3000 });
    const said = await line(page);
    if (!said.includes('已劃線') || !said.includes('復原')) fire('a-highlight-is-taken-back-from-its-field', `after 取消 in the field of a new highlight the line says ${JSON.stringify(said)}, want 已劃線 and 復原`);
    await page.locator('[data-mstatus-act]').dblclick({ timeout: 2000 }).catch(() => {});
    await page.waitForTimeout(400);
    if ((await drawn(page)).some((mark) => mark.id === id)) fire('a-highlight-is-taken-back-from-its-field', '復原 leaves the highlight');
    if (!(await line(page)).endsWith('重做')) fire('a-highlight-is-taken-back-from-its-field', `復原 pressed twice at once says ${JSON.stringify(await line(page))}, want what was taken back, and 重做`);
    await close();
  }

  // The title of a closed fold is on the page and its body is not, so the field
  // for words in the title stands after the fold.
  if (runs('a-folds-title-is-written-about')) {
    for (const width of [1440, 390]) {
      const { page, close } = await open({ path: ASKS, width });
      await clear(page);
      const title = await page.evaluate(() => {
        const text = document.createTreeWalker(document.querySelector('.y-prose details.callout:not([open]) > summary'), NodeFilter.SHOW_TEXT);
        for (let node = text.nextNode(); node; node = text.nextNode()) if (node.data.trim().length > 3) return node.data.trim().slice(0, 4);
        return null;
      });
      await choose(page, title);
      await page.keyboard.press('h');
      await page.waitForTimeout(500);
      const seen = await field(page).evaluate((text) => text.checkVisibility() && document.activeElement === text).catch(() => false);
      if (!seen) fire('a-folds-title-is-written-about', `at ${width}px the field for words in the title of a closed fold cannot be seen or written in`);
      await page.keyboard.press('Escape');
      await clear(page);
      await close();
    }
  }

  // An undo and a redo that nothing answered are still there to be asked for.
  if (runs('a-failed-step-can-be-taken-again')) {
    const { page, close } = await open();
    await clear(page);
    await choose(page, 'Delta passage stands in');
    await page.keyboard.press('q');
    const there = () => page.evaluate(() => [...document.querySelectorAll('mark[data-mark]')].some((mark) => mark.textContent.startsWith('Delta passage')));
    await page.waitForFunction(() => !document.querySelector('[data-mstatus-act]').hidden, null, { timeout: 3000 });
    for (const [step, want] of [['復原', false], ['重做', true]]) {
      await page.route('**/mark/*', (route) => route.abort());
      await page.click('[data-mstatus-act]');
      await page.waitForFunction(() => document.querySelector('[data-mstatus-alert]').textContent !== '', null, { timeout: 3000 }).catch(() => {});
      await page.unroute('**/mark/*');
      const said = await line(page);
      if (!said.includes('yomihon 沒有回應') || !said.endsWith(step)) fire('a-failed-step-can-be-taken-again', `a ${step} that nothing answered says ${JSON.stringify(said)}, want why and ${step} again`);
      await page.locator('[data-mstatus-act]').click({ timeout: 2000 }).catch(() => {});
      await page.waitForTimeout(500);
      if ((await there()) !== want) fire('a-failed-step-can-be-taken-again', `${step} pressed again after it failed leaves the mark ${want ? 'off' : 'on'} the page`);
    }
    await clear(page);
    await close();
  }

  // Back shows the page the browser stored, which was written before the marks
  // were made. They are drawn on it, and the reader is where they were.
  if (runs('a-page-come-back-to-shows-its-marks')) {
    const { page, context, close } = await open({ width: 390, height: 844 });
    await clear(page);
    const id = await highlight(page, 'Alpha passage opens');
    await page.keyboard.type('a thought that takes a line or two of the page');
    await page.keyboard.press('Meta+Enter');
    await field(page).waitFor({ state: 'detached', timeout: 3000 });
    const at = () => page.evaluate(() => Math.round(document.getElementById('the-third-passage').getBoundingClientRect().top));
    await page.evaluate(() => scrollBy({ top: document.getElementById('the-third-passage').getBoundingClientRect().top - 100, behavior: 'instant' }));
    const left = await at();
    await page.evaluate(() => location.assign('/marks'));
    await page.waitForURL('**/marks');
    await page.goBack({ waitUntil: 'load' });
    await page.waitForFunction((id) => document.querySelector(`mark[data-mark="${id}"]`), id, { timeout: 3000 }).catch(() => {});
    await page.waitForTimeout(300);
    const back = (await drawn(page)).find((mark) => mark.id === id);
    if (back?.kind !== 'thought' || !back.note) fire('a-page-come-back-to-shows-its-marks', `after Back the thought that was written is drawn as ${JSON.stringify(back)}`);
    if (Math.abs((await at()) - left) > 1) fire('a-page-come-back-to-shows-its-marks', `after Back the heading that stood at ${left}px stands at ${await at()}px`);
    // The same page, shown again after another tab has made a mark.
    const { id: other } = await keepByHand(context, { kind: 'question', quote: 'Gamma passage closes' });
    await page.evaluate(() => window.dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })));
    await page.waitForFunction((id) => document.getElementById(`mn-${id}`), other, { timeout: 3000 }).catch(() => {});
    if (!(await drawn(page)).some((mark) => mark.id === other && mark.text === 'Gamma passage closes')) fire('a-page-come-back-to-shows-its-marks', 'a mark made in another tab is not drawn when the page is shown again');
    if (Math.abs((await at()) - left) > 1) fire('a-page-come-back-to-shows-its-marks', `a mark drawn above the reader moved what they read from ${left}px to ${await at()}px`);
    await clear(page);
    await close();
  }
});
