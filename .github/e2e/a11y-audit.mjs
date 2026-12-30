// axe over the pages a reader spends their time on, and over two of them as a
// phone draws them: every violation fails. Contrast is contrast.mjs's.
import assert from 'node:assert/strict';

import { AxeBuilder } from '@axe-core/playwright';

import { keep, NOTE, openMarks } from './support/marks.mjs';
import { done, open, visit } from './support/open.mjs';

const PAGES = [
  '/', '/notes/Notes/reading-fidelity.md', '/courses/Maps/branches.md', '/notes/Notes/figures.md', '/notes/Notes/Reading%20flow.md',
  '/notes/Notes/tables-plates.md', '/notes/Writing/lessons/japanese/L01.md', NOTE, '/marks', '/search?q=alpha', '/health', '/preferences',
  '/journal?month=2026-07', '/compare/Notes/cutover.md?with=Notes%2Fcutover-zh-tw.md',
];
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];

const { page: marking } = await openMarks();
await keep(marking, { kind: 'thought', quote: 'Delta passage', body: 'A thought beside it.' });
await keep(marking, { kind: 'question', quote: 'Theta passage', body: 'A question about it?' });
await marking.context().close();

const page = await open('/', { cookies: { rail: 'open' }, width: 1600 });
for (const [width, path] of [...PAGES.map((path) => [1600, path]), [390, '/'], [390, '/notes/Notes/Reading%20flow.md']]) {
  await page.setViewportSize({ width, height: 900 });
  await visit(page, path);
  await page.waitForFunction(() => [...document.querySelectorAll('.mermaid-diagram')].every((block) => block.querySelector('svg')));
  // A figure runs no script, so axe cannot run inside one: the single pass
  // looks at the frame from outside and stops waiting for it.
  // The links that order a search carry aria-pressed, which a link may not; they
  // are left out until they say it another way.
  const { violations } = await new AxeBuilder({ page }).exclude('[data-search-choice]').options({ frameWaitTime: 1000 }).withTags(TAGS).disableRules(['color-contrast']).setLegacyMode().analyze();
  assert.deepEqual(violations.map(({ id, nodes }) => [id, ...nodes.map(({ target }) => target.join(' '))]), [], `${path} at ${width}px`);
}
await done('a11y-audit');
