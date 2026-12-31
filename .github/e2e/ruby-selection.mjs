// Selecting and copying across a ruby. A reading cannot be selected, so a triple
// click must still take the whole paragraph, and a copy writes the readings in
// full-width brackets, only where the words they stand over are covered in full.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { arrived } from './support/arrival.mjs';
import { baseUrl as BASE } from './support/base.mjs';

const BEFORE = '国境の長いトンネルを抜けると';
const AFTER = 'であった。夜の底が白くなった。';
const SNOW = `${BEFORE}雪国${AFTER}`;
const SNOW_READ = `${BEFORE}雪国（ゆきぐに）${AFTER}`;
const STATION_READ = '東京（とうきょう）駅（えき）と仮名を読む。';

const browser = await chromium.launch({ channel: 'chrome', headless: true });
try {
  const context = await browser.newContext({ viewport: { width: 1280, height: 900 }, permissions: ['clipboard-read', 'clipboard-write'] });
  const page = await context.newPage();
  await page.goto(`${BASE}/notes/Notes/ruby-selection.md`);
  await arrived(page);
  await page.evaluate(() => document.fonts.ready);
  const block = (tag, words) => page.locator(`.y-prose ${tag}`, { hasText: words });
  const snow = block('p', '国境');
  const station = block('p', '駅');
  const plain = block('p', '沒有讀音');
  const selected = () => page.evaluate(() => getSelection().toString().trimEnd());

  // Selects from the offset in one run of text to the offset in another.
  const select = (paragraph, from, to) => paragraph.evaluate((element, ends) => {
    const [anchor, focus] = ends.map(([words]) => {
      const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
      while (walker.nextNode()) if (walker.currentNode.data.trim() === words) return walker.currentNode;
      throw new Error(`no text of ${words}`);
    });
    getSelection().setBaseAndExtent(anchor, ends[0][1], focus, ends[1][1]);
  }, [from, to]);
  const tripleClick = async (paragraph, words) => {
    await select(paragraph, [words, 1], [words, 2]);
    const at = await page.evaluate(() => {
      const box = getSelection().getRangeAt(0).getBoundingClientRect();
      getSelection().removeAllRanges();
      return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
    });
    // The marks bar that a selection raises must not be over the next click.
    await page.locator('[data-marks-toolbar]').waitFor({ state: 'hidden' });
    await page.mouse.click(at.x, at.y, { clickCount: 3 });
    return selected();
  };
  const copy = async () => {
    await page.evaluate(() => navigator.clipboard.writeText('stale'));
    await page.keyboard.press('Control+c');
    return page.evaluate(() => navigator.clipboard.readText());
  };

  for (const readings of ['on', 'off']) {
    if (readings === 'off') await page.locator('[data-ruby-toggle]').click();
    await page.waitForFunction((want) => document.documentElement.dataset.ruby === want, readings);

    for (const words of [BEFORE, '雪国', AFTER]) assert.equal(await tripleClick(snow, words), SNOW, `a triple click in ${words}, readings ${readings}`);
    assert.equal(await copy(), SNOW_READ);
    assert.equal(await tripleClick(plain, '沒有讀音的一段中文，作為對照。'), '沒有讀音的一段中文，作為對照。');
    assert.equal(await tripleClick(block('li', '辞書').first(), 'を引く。'), '辞書を引く。');
    assert.equal(await tripleClick(block('li li', '図書館'), 'へ行く。'), '図書館へ行く。');

    for (const [paragraph, from, to, want] of [
      [snow, [BEFORE, 10], ['雪国', 2], '抜けると雪国（ゆきぐに）'],
      [snow, [BEFORE, 10], ['雪国', 1], '抜けると雪'],
      [snow, ['雪国', 1], [AFTER, 4], '国であった'],
      [snow, [AFTER, 0], [AFTER, 4], 'であった'],
      [snow, [AFTER, 2], [BEFORE, 10], '抜けると雪国（ゆきぐに）であ'],
      [station, ['東京', 1], ['と', 0], '京駅（えき）'],
      [station, ['東京', 0], ['東京', 2], '東京（とうきょう）'],
    ]) {
      await select(paragraph, from, to);
      const chosen = await selected();
      assert.equal(await copy(), want, `readings ${readings}`);
      assert.equal(await selected(), chosen, 'the copy changed what is selected');
    }

    await page.keyboard.press('Control+a');
    const all = await copy();
    for (const words of [SNOW_READ, STATION_READ, '図書館（としょかん）へ行く。']) assert.ok(all.includes(words), `the whole page copied without ${words}`);
  }

  // A press on a control inside a paragraph is not a selection of it.
  await station.evaluate((paragraph) => { paragraph.insertAdjacentHTML('beforeend', '<button type="button" id="pressed"><ruby>漢<rt>かん</rt></ruby>字</button>'); getSelection().removeAllRanges(); });
  await page.locator('#pressed').click({ clickCount: 3 });
  assert.equal((await selected()).includes('仮名'), false);
} finally {
  await browser.close();
}
console.log('PASS ruby-selection');
