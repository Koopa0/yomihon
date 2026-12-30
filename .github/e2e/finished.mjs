// Pressing the control at the end of a note says it is finished, in place and on
// its rows, and a page shown again draws what the server holds now.
import assert from 'node:assert/strict';

import { baseUrl, done, open, visit } from './support/open.mjs';

const page = await open('/notes/Course/C02.md');
const { request } = page.context();
const button = page.locator('[data-finish-control] button');
const sign = page.locator('[data-finished-note="Course/C02.md"]').first();
const pressed = (want) => page.waitForFunction((value) => document.querySelector('[data-finish-control] button').getAttribute('aria-pressed') === value, String(want), { timeout: 3000 })
  .catch(() => assert.fail(`the control does not say ${want ? 'finished' : 'not finished'}`));
const stored = async () => (await (await request.get(`${baseUrl}/finished`)).json()).includes('Course/C02.md');
const shownAgain = () => page.evaluate(() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })));

await pressed(false);
await button.click();
await pressed(true);
assert.equal(await stored(), true);
assert.equal(await sign.evaluate((element) => element.hidden), false, 'the row in the sidebar has no sign');
await visit(page, '/notes/Course/C02.md');
await pressed(true);

// Taken back in another tab, and this one then looked at again.
await request.delete(`${baseUrl}/finished/Course/C02.md`);
await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
await pressed(false);

// An answer read before a press never draws over the press.
let letGo;
const held = new Promise((resolve) => { letGo = resolve; });
await page.route('**/finished', async (route) => {
  const response = await route.fetch();
  await held;
  await route.fulfill({ response });
});
const asked = page.waitForRequest('**/finished');
await shownAgain();
await asked;
await button.click();
await pressed(true);
const answered = page.waitForResponse('**/finished');
letGo();
await answered;
await page.waitForTimeout(100);
await pressed(true);

// A press the server refuses changes nothing and says so.
await page.route('**/finished/**', (route) => route.fulfill({ status: 503, body: '' }));
await button.click();
await page.locator('[data-finish-control] .y-reply').filter({ hasText: /\S/ }).waitFor();
await pressed(true);

await request.delete(`${baseUrl}/finished/Course/C02.md`);
await done('finished');
