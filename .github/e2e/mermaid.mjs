// A Mermaid block becomes one drawing in the theme being read, named by its
// source, and one that cannot be drawn stays readable as its source.
import assert from 'node:assert/strict';

import { done, open } from './support/open.mjs';

const PLAIN = 'graph LR\n  A[source] --> B[drawing]';
const WRAPPED = 'graph LR\n  A["one<br>two"] --> B[drawing]';
const NAMED = 'graph LR\n  accTitle: The author named this\n  A --> B';

const read = async (sources, { theme, before, ...options } = {}) => {
  const page = await open('/notes/Notes/alpha.md', {
    cookies: theme ? { theme } : {},
    ...options,
    before: async (p) => {
      await before?.(p);
      const blocks = sources.map((source) => `<div class="mermaid-diagram" data-mermaid-code="${encodeURIComponent(source)}">${source.replaceAll('<', '&lt;')}</div>`).join('');
      await p.route('**/notes/Notes/alpha.md', async (route) => {
        const response = await route.fetch();
        await route.fulfill({ response, body: (await response.text()).replace('<div class="y-prose">', `<div class="y-prose">${blocks}`) });
      });
    },
  });
  await page.waitForFunction(() => document.documentElement.hasAttribute('data-mermaid-error')
    || [...document.querySelectorAll('.mermaid-diagram')].every((block) => block.querySelector('svg') || block.hasAttribute('data-mermaid-error')), null, { timeout: 10_000 });
  assert.equal(await page.locator('.mermaid-diagram').count(), sources.length);
  return page;
};
const fill = (page) => page.locator('.mermaid-diagram > svg .node rect').first().evaluate((node) => getComputedStyle(node).fill);

const dark = await read([PLAIN, WRAPPED, NAMED], { theme: 'dark' });
assert.equal(await dark.locator('.mermaid-diagram > svg').count(), 3, 'every block became one drawing');
// What Chrome's own accessibility tree calls each drawing.
const named = async (page) => {
  const client = await page.context().newCDPSession(page);
  const { root } = await client.send('DOM.getDocument');
  const { nodeIds } = await client.send('DOM.querySelectorAll', { nodeId: root.nodeId, selector: '.mermaid-diagram > svg' });
  const names = [];
  for (const nodeId of nodeIds) {
    const { nodes } = await client.send('Accessibility.getPartialAXTree', { nodeId, fetchRelatives: false });
    names.push(`${nodes[0].role?.value} ${nodes[0].name?.value}`.replace(/\s+/g, ' '));
  }
  await client.detach();
  assert.deepEqual(names, ['image graph LR A[source] --> B[drawing]', 'image graph LR A["one<br>two"] --> B[drawing]', 'image The author named this']);
};
await named(dark);
const darkFill = await fill(dark);

const follower = await read([PLAIN, WRAPPED, NAMED], { colorScheme: 'light' });
const lightFill = await fill(follower);
assert.notEqual(lightFill, darkFill);
const redrawn = (page, want) => page.waitForFunction((value) => [...document.querySelectorAll('.mermaid-diagram')].every((block) => {
  const node = block.querySelector(':scope > svg .node rect');
  return node && getComputedStyle(node).fill === value;
}), want, { timeout: 5000 })
  .catch(async () => assert.fail(`the diagram is drawn ${await fill(page)}, want ${want}`));
await follower.emulateMedia({ colorScheme: 'dark' });
await redrawn(follower, darkFill);
await named(follower);
// Back from the reading choices, where the reader chose light.
await follower.evaluate(() => {
  document.cookie = 'yomihon_theme=light;path=/';
  dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true }));
});
await redrawn(follower, lightFill);

const failed = await read([PLAIN], { before: (p) => p.route('**/mermaid.esm.min.mjs{,?*}', (route) => route.abort()) });
const block = failed.locator('.mermaid-diagram');
assert.equal(await block.textContent(), PLAIN);
const drawn = await block.evaluate((element) => {
  const { color, animationName, backgroundImage } = getComputedStyle(element);
  return { color, animationName, backgroundImage };
});
assert.ok(!/(, 0\)|\/ 0\))$/.test(drawn.color) && drawn.animationName === 'none' && drawn.backgroundImage === 'none', `the source of a diagram that did not come is hidden behind its placeholder: ${JSON.stringify(drawn)}`);
await done('mermaid');
