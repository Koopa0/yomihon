// A search result opens its note at the words that were searched for. The
// address names them as a text fragment, and only a browser says whether the
// fragment it was given finds them.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { arrived } from './support/arrival.mjs';
import { baseUrl as BASE } from './support/base.mjs';
import { settled } from './support/position.mjs';

const CASES = [
  // Two paragraphs, the second word cut short in the query; the open left
  // column at 1440px spells the same words ahead of the article.
  { query: '"alpha beta gamma"', note: 'Audit cross block', words: ['alpha', 'gamma'], widths: [390, 1440] },
  { query: '"alpha beta gamm"', note: 'Audit cross block', words: ['alpha', 'gamma'] },
  // Words the index cleaned of their markup.
  { query: 'primary', note: 'Excerpt landing', words: ['primary'] },
  // Chinese, where a word has no space round it; then a heading that the
  // contents repeat ahead of it, in two scripts, and struck-out words.
  { query: '獨角獸', note: '灰布帳冊', words: ['獨角獸'] },
  { query: '等待', note: '灰布帳冊', words: ['等待'], centred: true },
  { query: 'inkwell', note: '灰布帳冊', words: ['inkwell'], centred: true },
  { query: '取消', note: '灰布帳冊', words: ['取消'] },
  // Matches that begin or end inside a word, that run over two paragraphs,
  // that stand beside a hard line break, and beside a ruby.
  { query: 'れ、', note: 'Suffix landing', words: ['れ、'], widths: [390, 1600] },
  { query: '紫陽', note: 'Suffix landing', words: ['紫陽'] },
  { query: 'urmalin', note: 'Suffix landing', words: ['tourmaline'] },
  { query: '"銀杏並木の奥にある小さな倉庫の錠"', note: 'Suffix landing', words: ['銀杏'] },
  { query: '布団', note: 'Suffix landing', words: ['布団'] },
  { query: '雪柳', note: 'Suffix landing', words: ['雪柳'] },
  { query: '囲炉裏', note: 'Suffix landing', words: ['囲炉裏'] },
  { query: '山桜', note: 'Suffix landing', words: ['山桜'] },
  { query: '白い花', note: 'Suffix landing', words: ['白い花'], widths: [390, 1600] },
  { query: '白い花', note: 'Suffix landing', words: ['白い花'], ruby: 'off' },
  // Over a ruby, by its words and by its reading.
  { query: '木蓮の枝', note: 'Suffix landing', words: ['の枝のそば'] },
  { query: 'もくれんの枝', note: 'Suffix landing', words: ['の枝のそば'] },
  { query: 'もくれんの枝', note: 'Suffix landing', words: ['の枝のそば'], ruby: 'off' },
];

const browser = await chromium.launch({ channel: 'chrome', headless: true });
try {
  for (const { query, note, words, widths = [1100], centred = false, ruby = 'on' } of CASES) {
    for (const width of widths) {
      const context = await browser.newContext({ viewport: { width, height: 900 } });
      await context.addCookies([['rail', 'open'], ['ruby', ruby]].map(([name, value]) => ({ name: `yomihon_${name}`, value, url: BASE })));
      const page = await context.newPage();
      await page.goto(`${BASE}/search?q=${encodeURIComponent(query)}`);
      await page.locator(`a.y-found__item[href*="${encodeURIComponent(note)}"]`).first().click();
      await page.waitForURL((url) => decodeURIComponent(url.pathname).endsWith(`/${note}.md`));
      await arrived(page);
      await settled(page);
      for (const word of words) {
        const seen = await page.evaluate((want) => {
          const walker = document.createTreeWalker(document.querySelector('main article .y-prose'), NodeFilter.SHOW_TEXT);
          while (walker.nextNode()) {
            const index = walker.currentNode.data.indexOf(want);
            if (index < 0) continue;
            const range = document.createRange();
            range.setStart(walker.currentNode, index);
            range.setEnd(walker.currentNode, index + want.length);
            const { top, bottom } = range.getBoundingClientRect();
            return { top, bottom, down: top + scrollY, header: document.querySelector('.y-header').getBoundingClientRect().bottom };
          }
          return null;
        }, word);
        const where = `${query} at ${width}px: ${word} ${JSON.stringify(seen)}`;
        assert.ok(seen && seen.down > 900, `${where}, not below the first screen, so arriving would prove nothing`);
        assert.ok(seen.top >= 0 && seen.bottom <= 900, `${where}, off the screen`);
        // The browser puts a match in the middle; near the top it is the copy
        // in the contents that was found, not the heading.
        if (centred) assert.ok(Math.abs((seen.top + seen.bottom) / 2 - (seen.header + 900) / 2) <= 120, `${where}, not where the browser puts a match`);
      }
      await context.close();
    }
  }

  // A note read to its end before opens at the words at once, and not first at
  // the place it was left.
  const page = await browser.newPage({ viewport: { width: 1100, height: 900 } });
  await page.goto(`${BASE}/notes/Notes/Glass%20Tide.md`);
  await arrived(page);
  await page.evaluate(() => scrollTo({ top: document.documentElement.scrollHeight, behavior: 'instant' }));
  await page.waitForFunction(() => (localStorage.getItem('yomihon.positions') ?? '').includes('Glass Tide'));
  await page.addInitScript(() => {
    window.__furthest = 0;
    const look = () => {
      window.__furthest = Math.max(window.__furthest, scrollY);
      requestAnimationFrame(look);
    };
    look();
  });
  await page.goto(`${BASE}/search?q=${encodeURIComponent('"marked line clear"')}`);
  await page.locator('a.y-found__item[href*="Glass%20Tide"]').first().click();
  await page.waitForURL('**/Glass%20Tide.md*');
  await arrived(page);
  await settled(page);
  const [end, furthest] = await page.evaluate(() => [scrollY, window.__furthest]);
  assert.ok(end > 0 && furthest <= end + 2, `the note went to ${furthest} on its way to the words at ${end}`);
} finally {
  await browser.close();
}
console.log('PASS result-landing');
