// Reading aloud: the paragraphs an author marked, one after another, each in
// its own language by a voice of this device, with the reader told where it is
// and able to stop it. The voice itself is a stand-in that records what it is
// handed.
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

import { baseUrl as BASE } from './support/base.mjs';
import { installSpeechVoices } from './support/speech-voices.mjs';

const NO_VOICE = '找不到本機語音。請先安裝對應語言的朗讀語音，再試一次。';
const THREE = '/notes/Writing/lessons/japanese/L02.md';
const LANGUAGES = '/notes/Writing/lessons/languages/Read%20aloud.md';
const PRACTICE = '/notes/Writing/lessons/japanese/Practice%20only.md';
const PARAGRAPHS = ['一つ目の段落です。', '二つ目の段落です。', '三つ目の段落です。'];

const voice = (name, lang, localService = true, isDefault = false) => ({ name, lang, localService, default: isDefault });

const browser = await chromium.launch({ channel: 'chrome', headless: true });
const visit = async (path, options = {}) => {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  await installSpeechVoices(page, options);
  await page.goto(BASE + path);
  return page;
};
const handed = (page) => page.evaluate(() => window.__speechFixture.receipts);
const waitHanded = (page, count) => page.waitForFunction((n) => window.__speechFixture.receipts.length === n, count, { timeout: 4000 });
const now = (page) => page.evaluate(() => ({
  reading: [...document.querySelectorAll('[data-reading] p')].map((p) => p.textContent.trim()),
  speaking: document.querySelectorAll('[data-speaking]').length,
  said: document.querySelector('.y-ttsbar__status').textContent,
  running: document.querySelector('[data-readaloud-play]')?.getAttribute('aria-pressed'),
}));
const idle = async (page, said) => assert.deepEqual(await now(page), { reading: [], speaking: 0, said, running: 'false' });

try {
  // Read through in order, with the paragraph marked and counted; the ends
  // refuse, and a new speed reads the same paragraph again and goes on.
  let page = await visit(THREE);
  const beforeText = await page.evaluate(() => {
    const bar = document.querySelector('.y-ttsbar');
    return bar.getBoundingClientRect().bottom <= document.querySelector('.y-prose').getBoundingClientRect().top;
  });
  assert.ok(beforeText, 'playback controls interrupt the authored text');
  const previous = page.locator('.y-ttsbar__prev');
  const next = page.locator('.y-ttsbar__next');
  assert.equal(await previous.isDisabled(), true);
  await page.click('[data-readaloud-play]');
  for (const [index, words] of PARAGRAPHS.entries()) {
    await waitHanded(page, index + 1);
    assert.deepEqual(await now(page), { reading: [words], speaking: 1, said: `第 ${index + 1} 段，共 3 段`, running: 'true' });
    await page.evaluate(() => window.__speechFixture.end());
  }
  assert.deepEqual((await handed(page)).map(({ text }) => text), PARAGRAPHS);
  await idle(page, '播放完成');
  assert.equal(await next.isDisabled(), true);
  await page.click('[data-readaloud-play]');
  await waitHanded(page, 4);
  await page.click('.y-ttsbar [data-speech-rate="1.5"]');
  await waitHanded(page, 5);
  const { rate, text } = (await handed(page))[4];
  assert.deepEqual([rate, text], [1.5, PARAGRAPHS[0]]);
  await page.evaluate(() => window.__speechFixture.end());
  await waitHanded(page, 6);
  // Back at the first paragraph the button refuses, and the focus it held stays
  // in the bar.
  await previous.focus();
  await page.keyboard.press('Enter');
  await waitHanded(page, 7);
  assert.equal(await previous.isDisabled(), true);
  assert.equal(await page.evaluate(() => Boolean(document.activeElement.closest('.y-ttsbar, [data-readaloud-play]'))), true);
  const cancels = await page.evaluate(() => window.__speechFixture.cancels);
  await page.click('.y-ttsbar__stop');
  await page.waitForTimeout(100);
  assert.ok(await page.evaluate(() => window.__speechFixture.cancels) > cancels);
  assert.equal((await handed(page)).length, 7);
  await idle(page, '已停止');
  // A page that is left does not go on speaking.
  await page.click('[data-readaloud-play]');
  await waitHanded(page, 8);
  assert.equal(await page.evaluate(() => {
    dispatchEvent(new Event('pagehide'));
    return window.__speechFixture.pending;
  }), null);
  await page.close();

  // On a phone the page goes with the voice, on and back, and the way to stop it
  // stays.
  page = await visit(LANGUAGES);
  await page.setViewportSize({ width: 390, height: 500 });
  await page.click('[data-readaloud-play]');
  for (let index = 1; index <= 3; index += 1) {
    await waitHanded(page, index);
    await page.evaluate(() => window.__speechFixture.end());
  }
  await waitHanded(page, 4);
  const beneath = () => page.waitForFunction(() => {
    const bar = document.querySelector('.y-ttsbar').getBoundingClientRect();
    const words = document.querySelector('[data-reading] p').getBoundingClientRect();
    return bar.top >= 0 && bar.bottom <= words.top && words.bottom <= innerHeight;
  }, null, { timeout: 3000 });
  await beneath();
  for (let index = 5; index <= 7; index += 1) {
    await page.click('.y-ttsbar__prev');
    await waitHanded(page, index);
    await beneath();
  }
  await page.close();

  // Each passage goes out in the language the author named.
  page = await visit(LANGUAGES);
  await page.click('[data-readaloud-play]');
  const passages = [['ja', '朝です。'], ['zh-Hant', '早安。'], ['en', 'Good morning.'], ['fr', 'Bonjour.'], ['und', 'Neutral words.'], ['und-Latn', 'Undetermined Latin words.']];
  for (const index of passages.keys()) {
    await waitHanded(page, index + 1);
    await page.evaluate(() => window.__speechFixture.end());
  }
  assert.deepEqual((await handed(page)).map(({ lang, text }) => [lang, text]), passages);

  // A cell that says Japanese has a speaker, and no other cell does.
  const cells = page.locator('.y-cellspeak');
  const said = ['きゃ', 'か、かん', 'さん', 'バス', '今日'];
  assert.equal(await cells.count(), said.length);
  for (const index of said.keys()) {
    await cells.nth(index).click();
    await waitHanded(page, passages.length + index + 1);
  }
  const spoken = (await handed(page)).slice(passages.length);
  assert.deepEqual(spoken.map(({ text }) => text), said);
  assert.ok(spoken.every(({ lang, voice: by }) => lang === 'ja' && by.lang === 'ja-JP'));
  await cells.last().click();
  await page.waitForTimeout(100);
  assert.equal((await handed(page)).length, passages.length + said.length, 'a second press did not stop the cell');
  assert.equal((await now(page)).speaking, 0);
  await page.close();

  // The voice is one this device has, of the passage's language and script,
  // nearest in region; without one nothing is sent anywhere.
  const remote = voice('Remote', 'ja-JP', false, true);
  for (const [voices, passage, want] of [
    [[remote, voice('Local', 'ja_JP')], 0, 'Local'],
    [[remote], 0, null],
    [[voice('English', 'en-US', true, true)], 0, null],
    [[voice('Mainland', 'zh-CN', true, true), voice('Hong Kong', 'zh-HK')], 1, 'Hong Kong'],
    [[voice('Mainland', 'zh-CN', true, true)], 1, null],
    [[voice('British', 'en-GB', true, true), voice('American', 'en-US')], 2, 'American'],
    [[remote, voice('English', 'en-US', true, true)], 4, 'English'],
    [[remote, voice('Japanese', 'ja-JP')], 4, null],
  ]) {
    page = await visit(LANGUAGES, { voices });
    await page.locator('[data-tts]').nth(passage).click();
    if (want) await waitHanded(page, 1);
    else await page.waitForTimeout(200);
    assert.equal((await handed(page))[0]?.voice.name ?? null, want, JSON.stringify(voices));
    if (!want) await idle(page, NO_VOICE);
    await page.close();
  }

  // The browser may not have listed its voices yet: the press waits for them,
  // for a second, and a stop during the wait holds.
  page = await visit(LANGUAGES, { voices: [] });
  const first = page.locator('[data-tts]').first();
  const publish = () => page.evaluate((voices) => window.__speechFixture.setVoices(voices), [voice('Local', 'ja-JP')]);
  await first.click();
  await page.click('.y-ttsbar__stop');
  await publish();
  await page.waitForTimeout(200);
  assert.deepEqual(await handed(page), []);
  await page.reload();
  await first.click();
  await page.waitForFunction((message) => document.querySelector('.y-ttsbar__status').textContent === message, NO_VOICE, { timeout: 3000 });
  await page.reload();
  await first.click();
  await publish();
  await waitHanded(page, 1);
  // An error remains visible when the reader has passed the player.
  await page.setViewportSize({ width: 320, height: 440 });
  await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
  await page.evaluate(() => window.__speechFixture.error());
  await idle(page, '目前無法播放語音');
  assert.ok(await page.locator('.y-ttsbar__status').evaluate((status) => {
    const range = document.createRange();
    range.selectNodeContents(status);
    const box = range.getBoundingClientRect();
    return box.top >= document.querySelector('.y-header').getBoundingClientRect().bottom && box.bottom <= innerHeight;
  }), 'speech error appeared outside the viewport');
  await page.close();

  // A drill card with no marked paragraph is spoken, and refused, the same way.
  // Shuffling it says the new sentence; choosing from its own list says nothing
  // more than the list does.
  page = await visit(PRACTICE);
  await page.click('[data-slot-action="speak"]');
  await waitHanded(page, 1);
  assert.deepEqual((await handed(page)).map(({ lang, text }) => [lang, text]), [['ja', 'わたし']]);
  await page.evaluate(() => window.__speechFixture.error());
  assert.equal((await now(page)).said, '目前無法播放語音');
  await page.close();
  page = await visit('/notes/Writing/lessons/japanese/L01.md');
  const live = page.locator('.y-slotlive').first();
  const select = page.locator('.y-slotcard select').first();
  await select.selectOption({ index: 1 });
  assert.equal(await live.textContent(), '');
  await page.locator('[data-slot-action="shuffle"]').first().click();
  const [sentence, gloss, shown] = await page.evaluate(() => {
    const card = document.querySelector('.y-slotcard');
    const output = card.querySelector('.y-slotoutput').cloneNode(true);
    for (const reading of output.querySelectorAll('rt, rp')) reading.remove();
    return [...[...card.querySelectorAll('.y-slotlive > *')].map((part) => part.textContent), output.textContent.replace(/\s/g, '')];
  });
  assert.ok(sentence && shown.includes(sentence.replace(/\s/g, '')), `${shown} is shown and ${sentence} is said`);
  assert.equal(gloss, await page.locator('.y-slotgloss').first().textContent());
  // Changed while it is spoken, it falls silent, and the next press says the new one.
  const speak = page.locator('[data-slot-action="speak"]').first();
  await speak.click();
  await waitHanded(page, 1);
  await select.selectOption({ index: (await select.evaluate((one) => one.selectedIndex)) === 0 ? 1 : 0 });
  await speak.click();
  await waitHanded(page, 2);
  const drilled = (await handed(page)).map(({ text }) => text);
  assert.notEqual(drilled[1], drilled[0]);
  await page.close();

  // Without a speech engine nothing offers to speak.
  page = await browser.newPage();
  await page.addInitScript(() => delete window.speechSynthesis);
  await page.goto(BASE + LANGUAGES);
  assert.equal(await page.locator('.y-ttsbar, .y-cellspeak, [data-tts]').locator('visible=true').count(), 0);
} finally {
  await browser.close();
}
console.log('PASS read-aloud');
