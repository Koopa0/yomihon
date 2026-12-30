// What an author writes in a note runs nothing and fetches nothing, and if
// active markup ever reached the page the response's own policy would stop it.
// A listener on a second origin is the witness: it must hear nothing at all.
import assert from 'node:assert/strict';
import { readFile, writeFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { join } from 'node:path';

import { baseUrl, done, open } from './support/open.mjs';

const NOTE = '/notes/Notes/browser-boundary.md';
const heard = [];
const outside = createServer((request, response) => {
  heard.push(request.url);
  response.setHeader('Access-Control-Allow-Origin', '*');
  if (request.url === '/remote-script') response.setHeader('Content-Type', 'application/javascript');
  response.end(request.url === '/remote-script' ? 'globalThis.injectedRan = true' : '');
});
await new Promise((resolve) => { outside.listen(0, '127.0.0.1', resolve); });
const address = `127.0.0.1:${outside.address().port}`;

// The note names the listener wherever it names an outside address.
const file = join(process.env.YOMIHON_FIXTURE_ROOT, 'Notes/browser-boundary.md');
const authored = await readFile(file, 'utf8');
assert.ok(authored.split('BROWSER_BOUNDARY_ATTACKER').length > 10);
await writeFile(file, authored.replaceAll('BROWSER_BOUNDARY_ATTACKER', address));
try {
  for (let tries = 0; ; tries += 1) {
    if ((await (await fetch(baseUrl + NOTE)).text()).includes(address)) break;
    assert.ok(tries < 100, 'the server never read the note again');
    await new Promise((resolve) => { setTimeout(resolve, 100); });
  }

  let policy;
  const page = await open(NOTE, {
    before: (p) => p.on('response', (response) => { if (response.url() === baseUrl + NOTE) policy = response.headers()['content-security-policy']; }),
  });
  const prose = page.locator('.y-prose');
  // The few elements an author may write stand bare; all others are words.
  assert.equal(await prose.locator('ruby[lang="ja"] > rt[lang="ja"]').count(), 1);
  assert.equal(await prose.locator('br').count(), 1);
  const bare = await prose.locator('kbd, sub, sup, mark, u').evaluateAll((all) => all.map((element) => `${element.localName} ${element.attributes.length} ${element.textContent}`));
  assert.deepEqual(bare, ['kbd 0 Ctrl', 'sub 0 2', 'sup 0 2', 'mark 0 marked', 'u 0 under']);
  assert.equal(await prose.locator('script, meta, link, iframe, form, video, source, style, img, [onclick], [onerror]').count(), 0);
  assert.ok((await prose.textContent()).includes('<script>globalThis.noteScriptRan=true</script>'), 'the script is not shown as text');
  assert.equal(await prose.locator(`a[href="http://${address}/markdown-image"]`).textContent(), 'remote pixel');

  // Every script of the page carries the response's nonce, and nothing else runs.
  const nonce = policy.match(/script-src 'nonce-([^']+)' 'strict-dynamic'/)?.[1];
  const nonces = await page.locator('script').evaluateAll((all) => all.map((script) => script.nonce));
  assert.ok(nonce && nonces.length > 1 && nonces.every((value) => value === nonce), `scripts carry ${nonces} under ${policy}`);
  assert.ok(policy.includes("script-src-attr 'none'"));
  await page.keyboard.press('ControlOrMeta+k');
  assert.ok(await page.evaluate(() => document.activeElement.matches('.y-searchfield [data-live-search-input]')), 'the application does not run');
  await page.waitForTimeout(250);
  assert.deepEqual(heard, [], 'the note reached the outside by itself');

  // The same page with active markup put in behind the renderer's back.
  const own = [];
  const hostile = [
    '<script>globalThis.injectedRan = true</script>',
    '<img src="/static/nothing.png" onerror="globalThis.injectedRan = true">',
    `<script src="http://${address}/remote-script"></script>`,
    '<script src="/static/yomihon.js?hostile"></script>',
    `<img src="http://${address}/image">`,
    `<link rel="prefetch" href="http://${address}/prefetch">`,
    `<iframe src="http://${address}/frame"></iframe>`,
    `<video poster="http://${address}/poster"><source src="http://${address}/media"></video>`,
    `<style>@import url("http://${address}/import"); .y-prose { background: url("http://${address}/style") }</style>`,
  ].join('');
  let planted = false;
  const attacked = await open(NOTE, {
    before: async (p) => {
      p.on('response', (response) => { if (response.url().includes('?hostile')) own.push(response.url()); });
      await p.route(baseUrl + NOTE, async (route) => {
        const response = await route.fetch();
        const body = await response.text();
        planted = body.includes('<p>BROWSER-BOUNDARY-END</p>');
        await route.fulfill({ response, body: body.replace('<p>BROWSER-BOUNDARY-END</p>', hostile) });
      });
    },
  });
  assert.ok(planted);
  await attacked.waitForTimeout(300);
  assert.equal(await attacked.evaluate(() => globalThis.injectedRan), undefined, 'injected script ran');
  assert.deepEqual(own, [], 'a script without the nonce was loaded');
  assert.deepEqual(heard, [], 'injected markup reached the outside');
} finally {
  await writeFile(file, authored);
  outside.close();
}
await done('browser-boundary');
