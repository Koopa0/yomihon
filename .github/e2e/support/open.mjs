// One Chrome for a probe, and pages in it as a reader would have them. A probe
// that throws ends the process, and playwright takes the browser with it.
import { chromium } from 'playwright-core';

import { arrived } from './arrival.mjs';
import { baseUrl } from './base.mjs';

export { baseUrl };
// Chrome's local-network checks treat loopback as private, which a real address
// outside is not: left on, they would close ways out that are open in use, and
// a listener standing in for the outside would hear nothing.
export const browser = await chromium.launch({ channel: 'chrome', headless: true, args: ['--disable-features=LocalNetworkAccessChecks'] });

// open gives an arrived page in a context of its own. cookies are the reader's
// stored choices, before runs on the page ahead of its first request, and
// anything else in options is playwright's.
export async function open(path, { width = 1280, height = 800, cookies = {}, before, ...options } = {}) {
  const context = await browser.newContext({ viewport: { width, height }, reducedMotion: 'reduce', ...options });
  await context.addCookies(Object.entries(cookies).map(([name, value]) => ({ name: `yomihon_${name}`, value, url: baseUrl })));
  const page = await context.newPage();
  await before?.(page);
  await visit(page, path);
  return page;
}

export async function visit(page, path) {
  const response = await page.goto(baseUrl + path, { waitUntil: 'load' });
  if (response.status() !== 200) throw new Error(`${path} answered ${response.status()}, want 200`);
  await arrived(page);
  await page.evaluate(() => document.fonts.ready);
}

export async function done(name) {
  await browser.close();
  console.log(`PASS ${name}`);
}
