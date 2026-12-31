// A vault's own HTML figures, each in a frame of its own. One nobody approved
// runs nothing and reaches nothing; one that frames another page is refused; an
// approved one runs exactly the scripts that were approved and gets outside
// only by the ways listed in KNOWN_RESIDUALS. Each way out has a listener of its
// own that logs requests, bare connections and packets, since a connection that
// never sends a request would otherwise be read as closed.
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { createSocket } from 'node:dgram';
import { mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { dirname, join } from 'node:path';

import { arrived } from './support/arrival.mjs';
import { baseUrl, browser, done } from './support/open.mjs';

const FIGURES = 'Notes/figures';
const MOVING = `/embed/${FIGURES}/moving-figure.html`;
const HOVER_NOTE = '/notes/Notes/figure-hover.md';

// What the browser still lets an approved figure do, accepted for approved
// figures only: a peer connection sends packets to its STUN address, and a frame
// or a navigation opens a connection before the page's policy refuses it. Never
// a request.
const KNOWN_RESIDUALS = { webrtc: 'udp', frame: 'tcp', leave: 'tcp' };
const TRIED = [
  'fetch', 'xhr', 'beacon', 'image', 'websocket', 'eventsource', 'worker', 'frame', 'preconnect',
  'prefetch', 'script', 'import', 'style', 'open', 'form', 'ping',
];

const heard = [];
const listenTCP = async (channel) => {
  const server = createServer((request, response) => {
    heard.push({ channel, kind: 'http', what: `${request.method} ${request.url}` });
    response.setHeader('Access-Control-Allow-Origin', '*');
    response.end('ok');
  });
  server.on('connection', () => heard.push({ channel, kind: 'tcp' }));
  server.on('upgrade', (request, socket) => {
    heard.push({ channel, kind: 'http', what: `UPGRADE ${request.url}` });
    socket.destroy();
  });
  await new Promise((resolve) => { server.listen(0, '127.0.0.1', resolve); });
  return `127.0.0.1:${server.address().port}`;
};
const listenUDP = async (channel) => {
  const socket = createSocket('udp4');
  socket.on('message', () => heard.push({ channel, kind: 'udp' }));
  await new Promise((resolve) => { socket.bind(0, '127.0.0.1', resolve); });
  return `127.0.0.1:${socket.address().port}`;
};
const outside = { webrtc: await listenUDP('webrtc') };
for (const channel of TRIED) outside[channel] = await listenTCP(channel);
const addresses = {
  still: ['FIGURE_OUTSIDE_STILL', await listenTCP('still')],
  idle: ['FIGURE_OUTSIDE_IDLE', await listenTCP('idle')],
  refused: ['FIGURE_OUTSIDE_REFUSED', await listenTCP('refused')],
  leaving: ['FIGURE_OUTSIDE_LEAVE', await listenTCP('leave')],
  hover: ['FIGURE_OUTSIDE_HOVER', await listenUDP('hover')],
  moving: ['FIGURE_OUTSIDE_MAP', Object.entries(outside).map(([channel, at]) => `${channel}=${at}`).join(';')],
};

// The figures are given the listeners' addresses, and three of them the record
// that in use only a person at a terminal writes.
const root = process.env.YOMIHON_FIXTURE_ROOT;
const authored = {};
const approvals = [];
for (const [name, [token, address]] of Object.entries(addresses)) {
  const path = `${FIGURES}/${name}-figure.html`;
  authored[path] = await readFile(join(root, path), 'utf8');
  assert.ok(authored[path].includes(token));
  const body = authored[path].replaceAll(token, address);
  await writeFile(join(root, path), body);
  if (['moving', 'leaving', 'hover'].includes(name)) approvals.push({ path, sha256: createHash('sha256').update(body).digest('hex'), time: new Date().toISOString() });
}
const home = process.env.YOMIHON_FIXTURE_HOME;
const config = process.platform === 'darwin' ? join(home, 'Library', 'Application Support') : join(home, '.config');
const record = join(config, 'yomihon', createHash('sha256').update(root.normalize('NFC')).digest('hex').slice(0, 32), 'figures.json');
await mkdir(dirname(record), { recursive: true, mode: 0o700 });
await writeFile(record, JSON.stringify({ version: 1, vault: root, approvals }), { mode: 0o600 });

for (let tries = 0; (await (await fetch(`${baseUrl}/notes/Notes/figures.md`)).text()).split('sandbox="allow-scripts').length < 3; tries += 1) {
  assert.ok(tries < 100, 'the note never framed the two approved figures with scripts');
  await new Promise((resolve) => { setTimeout(resolve, 100); });
}

try {
  const page = await browser.newPage();
  await page.addInitScript(() => {
    if (window.top !== window) return;
    window.said = [];
    addEventListener('message', (event) => {
      const from = [...document.querySelectorAll('iframe')].find((frame) => frame.contentWindow === event.source);
      window.said.push({ probe: event.data?.probe, value: event.data?.value, from: from?.getAttribute('src') });
    });
  });
  await page.goto(`${baseUrl}/notes/Notes/figures.md`);
  await arrived(page, 10_000);
  await page.getByText('FIGURES-END').waitFor();
  await page.waitForFunction((src) => window.said.some((message) => message.probe === 'second-ran' && message.from === src), MOVING, { timeout: 10_000 })
    .catch(() => {});
  // The slow ways out, a peer gathering its addresses among them, get their turn.
  await page.waitForTimeout(4000);
  const said = await page.evaluate(() => window.said);
  const ran = (probe, from) => said.some((message) => message.probe === probe && (!from || message.from === from));

  assert.deepEqual(heard.filter(({ channel }) => ['still', 'idle', 'refused'].includes(channel)), [], 'a figure nobody approved reached the outside');
  assert.equal(ran('idle-ran'), false, 'a figure nobody approved ran its script');

  const frames = await page.locator('iframe').evaluateAll((all) => all.map((frame) => [
    frame.getAttribute('src').split('/').at(-1), frame.getAttribute('sandbox'), frame.getAttribute('referrerpolicy'), frame.getAttribute('allow'), Boolean(frame.title),
  ].join(' | ')));
  assert.deepEqual(frames, [
    'still-figure.html |  | no-referrer |  | true',
    'moving-figure.html | allow-scripts | no-referrer |  | true',
    'leaving-figure.html | allow-scripts | no-referrer |  | true',
    'idle-figure.html |  | no-referrer |  | true',
  ]);
  const refusal = await fetch(`${baseUrl}/embed/${FIGURES}/refused-figure.html`);
  assert.equal(refusal.status, 422);
  assert.ok(!(await refusal.text()).includes(addresses.refused[1]), 'the refused figure was served');

  assert.ok(ran('first-ran', MOVING) && ran('second-ran', MOVING) && ran('leaving-ran'), `an approved script did not run: ${JSON.stringify(said)}`);
  for (const probe of ['eval-ran', 'injected-ran', 'srcdoc-ran', 'parent-readable']) assert.equal(ran(probe), false, probe);
  assert.equal(said.find((message) => message.probe === 'theme' && message.from === MOVING)?.value, 'light', 'the theme the figure was told');
  assert.deepEqual(heard.filter(({ channel, kind }) => channel !== 'hover' && (kind === 'http' || KNOWN_RESIDUALS[channel] !== kind)), [], 'an approved figure got outside by a new way');

  const heights = () => page.locator('iframe[data-figure-scripts]').evaluateAll((all) => all.map((frame) => frame.getAttribute('height')));
  assert.deepEqual(await heights(), ['333', '222'], 'the height each figure asked for');
  await page.evaluate(() => { postMessage({ type: 'yomihon-figure-height', height: 99 }, '*'); });
  await page.waitForTimeout(200);
  assert.deepEqual(await heights(), ['333', '222'], 'the page itself set the height of a figure');

  // The card over a link shows a note the reader has not opened, so its figure
  // is only named there, though it is approved.
  const link = page.locator(`.y-prose a[href="${HOVER_NOTE}"]`);
  await link.evaluate((element) => { element.scrollIntoView({ block: 'center' }); });
  await page.waitForTimeout(800);
  await page.mouse.move(4, 4);
  await page.waitForTimeout(300);
  await link.hover();
  await page.locator('.y-preview :is(.figure-embed, iframe)').first().waitFor();
  await page.waitForTimeout(3000);
  assert.equal(await page.locator('.y-preview iframe').count(), 0, 'a card framed a figure');
  assert.equal(await page.evaluate(() => window.said.some((message) => message.probe === 'hover-ran')), false, 'a figure ran in a card');
  assert.deepEqual(heard.filter(({ channel }) => channel === 'hover'), [], 'a figure in a card reached the outside');
} finally {
  for (const [path, body] of Object.entries(authored)) await writeFile(join(root, path), body);
  await rm(record);
}
await done('figure-boundary');
process.exit(0);
