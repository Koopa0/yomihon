// Behavior lock for the page that holds two notes at once.
//
// Side by side, the two are beside one another and each moves on its own —
// which is the whole reason a reader opens this page rather than two windows.
// Where two columns no longer fit, one note is in view at a time, the page
// never scrolls sideways, and the strip above them reaches the other note by
// keyboard alone. And whichever the width, a column is the note's own article:
// what a reader sees here is what they would see opening that note, under the
// names that column's places answer to — its contents list included, which
// marks where its own note is being read and never where the other one is.
//
// The measurements are of laid-out boxes rather than of declared rules: a
// grid that stacks, a column that stopped being its own scroller, and a page
// grown sideways by something inside it are all invisible to the stylesheet
// and plain in the geometry.
//
// Env: YOMIHON_BASE, PAGE_PATH (a side-by-side address), and MUTATE.
// MUTATE=list prints every watched regression.
import { arrived } from './support/arrival.mjs';
import { chromium } from 'playwright-core';


import { baseUrl as BASE } from './support/base.mjs';
const PAGE = process.env.PAGE_PATH || '/compare/Notes/cutover.md?with=Notes%2Fcutover-zh-tw.md';
const MUTATE = process.env.MUTATE || '';

// The id space the second column's places answer to, spelled here as the
// literal bytes the page carries. Read out of a constant it would agree with
// whatever the page happened to write, including nothing at all.
const COLUMN_B_PREFIX = 'b-';

const SITES = [
  'one-comparison-heading',
  'columns-side-by-side',
  'column-reading-gutter',
  'columns-scroll-alone',
  'narrow-tabs-switch-columns',
  'narrow-no-sideways-scroll',
  'column-is-the-note',
  'align-levels-the-columns',
  'contents-mark-stays-in-its-column',
];

class LockFired extends Error {
  constructor(site, message) {
    super(message);
    this.site = site;
  }
}
class ProbeBroken extends Error {}
class NotApplied extends Error {}

const fail = (site, message) => {
  if (!SITES.includes(site)) throw new ProbeBroken(`BROKEN compare-columns: unknown assertion site ${site}`);
  throw new LockFired(site, `FAIL compare-columns: ${message}`);
};
const broken = (message) => { throw new ProbeBroken(`BROKEN compare-columns: ${message}`); };
const notApplied = (message) => { throw new NotApplied(`NOT-APPLIED compare-columns: ${message}`); };

// weakenStylesheet appends one rule to the served stylesheet, which is how a
// layout rule is taken away without touching the tree.
const weakenStylesheet = (rule) => async (page) => {
  let seen = 0;
  await page.route('**/static/app.css{,?*}', async (route) => {
    const response = await route.fetch();
    const original = await response.text();
    seen += 1;
    await route.fulfill({ response, body: `${original}\n${rule}\n` });
  });
  return () => (seen > 0 ? '' : 'app.css was never requested, so the override reached no page');
};

// rewritePage serves the page itself with one substitution made, for the
// regressions that are a change in what the server wrote rather than in how it
// is laid out. replaceAll, so a changed body means a body wholly rewritten and
// a needle that matched nothing still reports itself.
const rewritePage = (needle, replacement, what) => async (page) => {
  let applied = false;
  let served = 0;
  await page.route((url) => url.pathname.startsWith('/compare/'), async (route) => {
    const response = await route.fetch();
    const original = await response.text();
    served += 1;
    const body = original.replaceAll(needle, replacement);
    applied = applied || body !== original;
    await route.fulfill({ response, body });
  });
  return () => {
    if (served === 0) return 'the side-by-side page was never served, so the rewrite reached nothing';
    return applied ? '' : `${what} matched nothing in the page`;
  };
};

const rewriteScript = (needle, replacement, what) => async (page) => {
  let applied = false;
  let served = 0;
  await page.route('**/static/contents.js{,?*}', async (route) => {
    const response = await route.fetch();
    const original = await response.text();
    served += 1;
    const body = original.replaceAll(needle, replacement);
    applied = applied || body !== original;
    await route.fulfill({ response, body });
  });
  return () => {
    if (served === 0) return 'contents.js was never requested, so the rewrite reached no page';
    return applied ? '' : `${what} matched nothing in the script`;
  };
};

// The comparison heading is one page-owned element, independent of the
// note titles. A dead or ambiguous match leaves the response intact and fails
// the applied proof after navigation rather than passing as a caught fault.
const removeComparisonHeading = async (page) => {
  let matches = 0;
  let served = 0;
  await page.route((url) => url.pathname.startsWith('/compare/'), async (route) => {
    const response = await route.fetch();
    const original = await response.text();
    const heading = /<h1 class="y-offscreen" lang="[^"]+">[^<]*<\/h1>/g;
    const found = [...original.matchAll(heading)];
    served += 1;
    matches = found.length;
    await route.fulfill({ response, body: matches === 1 ? original.replace(found[0][0], '') : original });
  });
  return () => (served === 1 && matches === 1 ? '' : `comparison heading matched ${matches} sites in ${served} responses, want one`);
};

// A heading above the grid cannot take one of its note cells. The fault
// relocates that one heading into that one grid, with both sites guarded.
const putHeadingInGrid = async (page) => {
  let headings = 0;
  let grids = 0;
  let served = 0;
  let above = false;
  await page.route((url) => url.pathname.startsWith('/compare/'), async (route) => {
    const response = await route.fetch();
    const original = await response.text();
    const heading = [...original.matchAll(/<h1 class="y-offscreen" lang="[^"]+">[^<]*<\/h1>/g)];
    const grid = [...original.matchAll(/<main\b[^>]*class="y-compare"[^>]*>/g)];
    served += 1;
    headings = heading.length;
    grids = grid.length;
    above = headings === 1 && grids === 1 && heading[0].index < grid[0].index;
    const body = above ? original.replace(heading[0][0], '').replace(grid[0][0], grid[0][0] + heading[0][0]) : original;
    await route.fulfill({ response, body });
  });
  return () => (served === 1 && headings === 1 && grids === 1 && above ? '' : `heading/grid sites = ${headings}/${grids}, above = ${above}, responses = ${served}, want one of each above`);
};

const MUTATIONS = {
  'orphan-column-gutter': {
    target: 'column-reading-gutter',
    apply: weakenStylesheet('@media (min-width:1101px){.y-compare__column .y-article{--gutter-read:48px !important}}'),
  },
  // The wide gutter declared without the width it belongs to. The selector
  // out-weighs the phone and tablet gutters on the bare article wherever it
  // applies, so the narrow columns keep the wide gutter. Written unwrapped and
  // appended, as the source would read if the media query were dropped.
  'unwrap-column-gutter': {
    target: 'column-reading-gutter',
    apply: weakenStylesheet('.y-compare__column .y-article{--gutter-read:28px}'),
  },
  // The same fault confined to the tablet band, so the 900px measurement is
  // reached on its own rather than after the 1100px one has already fired.
  'wide-column-gutter-on-tablets': {
    target: 'column-reading-gutter',
    apply: weakenStylesheet('@media (max-width:1023px){.y-compare__column .y-article{--gutter-read:28px}}'),
  },
  'let-the-heading-take-a-grid-cell': {
    target: 'columns-side-by-side',
    apply: putHeadingInGrid,
  },
  'drop-the-comparison-heading': {
    target: 'one-comparison-heading',
    apply: removeComparisonHeading,
  },
  // The grid collapsed to one track: the two notes are still both on the page
  // and no longer beside one another, which is the page's whole claim.
  'merge-the-columns': {
    target: 'columns-side-by-side',
    apply: weakenStylesheet('.y-compare{grid-template-columns:1fr !important}'),
  },
  // The columns stop being scrollers of their own, so the document scrolls and
  // moving through one note carries the other away with it.
  'let-the-columns-share-a-scrollbar': {
    target: 'columns-scroll-alone',
    apply: weakenStylesheet('.y-compare__column{overflow:visible !important;max-height:none !important}'),
  },
  // The links to the columns gone, which is the only way to the other note
  // once the columns are stacked and one of them fills the screen. Both of the
  // regressions below are written inside the width they belong to: a rule that
  // also changed the wide layout would be caught by an assertion made earlier,
  // and a mode has to answer for the site it names.
  'drop-the-narrow-tabs': {
    target: 'narrow-tabs-switch-columns',
    apply: weakenStylesheet('@media (max-width:1100px){.y-compare__tab{display:none !important}}'),
  },
  // Something inside a column setting the page's floor, which is the trap the
  // minimum width on the grid children exists to close.
  'let-a-column-set-the-floor': {
    target: 'narrow-no-sideways-scroll',
    apply: weakenStylesheet('@media (max-width:1100px){.y-compare__column{min-width:760px !important}}'),
  },
  // One element taken out of the second column, so what the page shows there
  // stops being the note.
  'break-column-identity': {
    target: 'column-is-the-note',
    apply: rewritePage('<div class="y-related" id="b-_y-end"', '<div class="y-related" data-broken id="b-_y-end"', 'the end block marker'),
  },
  // The levelling that answers the press, gone: the control still takes its
  // pressed state and the other column stays where it was.
  'never-level-the-columns': {
    target: 'align-levels-the-columns',
    apply: rewriteScript('follow(1);', ';', 'the levelling the press asks for'),
  },
  // Both contents lists computed against one reading position again, which is
  // what the module did before a page could hold two notes: the mark lands in
  // whichever column the position was read from, and the other note's list is
  // left with none.
  'let-one-mark-answer-for-both': {
    target: 'contents-mark-stays-in-its-column',
    apply: rewriteScript(
      "list.closest('[data-note-column]') ?? document",
      'document',
      'the column a contents list answers for',
    ),
  },
};

for (const [name, mutation] of Object.entries(MUTATIONS)) {
  if (!SITES.includes(mutation.target)) {
    console.error(`compare-columns: mutation ${name} aims at unknown site ${mutation.target}`);
    process.exit(2);
  }
}
for (const site of SITES) {
  if (!Object.values(MUTATIONS).some((mutation) => mutation.target === site)) {
    console.error(`compare-columns: assertion site ${site} has no mutation`);
    process.exit(2);
  }
}

if (MUTATE === 'list') {
  for (const name of Object.keys(MUTATIONS)) console.log(name);
  process.exit(0);
}
if (MUTATE && !Object.hasOwn(MUTATIONS, MUTATE)) {
  console.error(`compare-columns: unknown MUTATE mode ${MUTATE}`);
  process.exit(2);
}

// articleOf cuts one note's article out of a served page. Articles do not nest
// here, so the close that ends one is the first one after it opens.
const articleOf = (html, from) => {
  const at = html.indexOf('<article class="y-article"', from);
  if (at < 0) return '';
  const end = html.indexOf('</article>', at);
  if (end < 0) return '';
  return html.slice(at, end + '</article>'.length);
};

const boxOf = (locator) => locator.evaluate((element) => {
  const rect = element.getBoundingClientRect();
  return { left: rect.left, top: rect.top, width: rect.width, height: rect.height };
});

// A note's outline sits below the comparison heading. All other article
// bytes still have to match the standalone note, including authored levels.
// A column's page names its note and offers the controls that act on the whole
// note itself, so of the note's own page the column keeps what is left once its
// folders and its toolbar are set aside: the mark that says it is a draft.
// The bookmark's ribbon and the count beside the sections are the furniture of
// a note's own page, which has one header for the ribbon to hang from and the
// margin the numbers stand in, so the column leaves both out too.
const DRAFT_MARK = /<span class="y-notewhere__draft"[^>]*><span[^>]*><\/span>[^<]*<\/span>/;
const nestedArticle = (article) => article
  .replace(/<p class="y-notewhere"([^>]*)>([\s\S]*?)<\/p>/, (_row, attrs, inner) => {
    const draft = DRAFT_MARK.exec(inner)?.[0];
    return draft ? `<p class="y-notewhere"${attrs}>${draft}</p>` : '';
  })
  .replace(/<div class="y-notetools"[^>]*>[\s\S]*?<\/div>/, '')
  .replace(/<span class="y-ribbon"[^>]*>[\s\S]*?<\/svg><\/span>/, '')
  .replace('<div class="y-prose" data-section-numbers>', '<div class="y-prose">')
  .replace(/<\/?h([1-6])(?=[ >])/g,
    (tag, level) => tag.slice(0, -1) + Math.min(Number(level) + 1, 6));

const browser = await chromium.launch({ channel: 'chrome', headless: true });
try {
  // Short enough that a note of the fixture's length overflows a column, so
  // "each column moves on its own" has something to move.
  const context = await browser.newContext({ viewport: { width: 1280, height: 440 } });
  const page = await context.newPage();
  const proof = MUTATE ? await MUTATIONS[MUTATE].apply(page) : null;

  const served = await page.goto(BASE + PAGE, { waitUntil: 'load' });
  await arrived(page);
  if (proof) {
    const issue = proof();
    if (issue) notApplied(`${MUTATE}: ${issue}`);
  }

  const pageHeadings = await page.locator('h1').allTextContents();
  const titles = await page.locator('.y-compare__tabs a').allTextContents();
  const expectedTitle = `${titles[0]} 與 ${titles[1]} 對照閱讀`;
  if (pageHeadings.length !== 1 || pageHeadings[0] !== expectedTitle) {
    fail('one-comparison-heading', `caught: comparison h1 = ${JSON.stringify(pageHeadings)}, want ${JSON.stringify([expectedTitle])}`);
  }

  const columnA = page.locator('#compare-a');
  const columnB = page.locator('#compare-b');
  if ((await columnA.count()) !== 1 || (await columnB.count()) !== 1) {
    broken(`${PAGE} does not draw two columns, so nothing here can be judged`);
  }

  const wide = { a: await boxOf(columnA), b: await boxOf(columnB) };
  if (wide.a.left >= wide.b.left || Math.abs(wide.a.top - wide.b.top) > 1) {
    fail('columns-side-by-side', `caught: columns are not left-to-right on one row: ${JSON.stringify(wide)}`);
  }
  if (wide.a.left === wide.b.left) {
    fail('columns-side-by-side', `both columns start at x=${wide.a.left}, so the two notes are stacked where there is room for both`);
  }
  for (const [name, box] of Object.entries(wide)) {
    if (box.width > 1280 * 0.55) {
      fail('columns-side-by-side', `column ${name} is ${Math.round(box.width)}px of a 1280px page, so it is not sharing the width`);
    }
  }

  for (const width of [1280, 1101, 1100, 900, 390]) {
    await page.setViewportSize({ width, height: 440 });
    const gutters = await page.locator('.y-compare__column .y-article').evaluateAll(articles => articles.map(article => {
      const style = getComputedStyle(article);
      return [style.paddingLeft, style.paddingRight];
    }));
    const expected = width > 1100 ? '28px' : width <= 720 ? '20px' : width <= 1023 ? '32px' : '48px';
    if (gutters.length !== 2 || gutters.some(sides => sides.some(side => side !== expected))) {
      fail('column-reading-gutter', `caught: at ${width}px column gutters = ${JSON.stringify(gutters)}, want ${expected} on both sides`);
    }
  }
  await page.setViewportSize({ width: 1280, height: 440 });

  // The content has to be taller than the window for a scroller to have
  // anywhere to go. That is a fact about the fixture, not about the layout.
  const articleHeight = await columnB.locator('article.y-article').evaluate((el) => el.getBoundingClientRect().height);
  if (articleHeight <= 440) {
    broken(`the second note is ${Math.round(articleHeight)}px tall in a 440px window, so a column has nothing to scroll`);
  }
  const scrolled = await page.evaluate(() => {
    const [a, b] = [document.getElementById('compare-a'), document.getElementById('compare-b')];
    const ownScroller = (el) => el.scrollHeight - el.clientHeight > 20;
    if (!ownScroller(a) || !ownScroller(b)) return { ownScroller: false, moved: 0, other: 0 };
    b.scrollTop = 0;
    a.scrollTop = 0;
    a.scrollTop = 120;
    return { ownScroller: true, moved: a.scrollTop, other: b.scrollTop };
  });
  if (!scrolled.ownScroller) {
    fail('columns-scroll-alone', 'neither column is a scroller of its own, so moving through one note carries the other with it');
  }
  if (scrolled.moved < 100) {
    broken(`column A took only ${scrolled.moved}px of a 120px scroll, so this measurement says nothing`);
  }
  if (scrolled.other !== 0) {
    fail('columns-scroll-alone', `moving column A by ${scrolled.moved}px moved column B to ${scrolled.other}px`);
  }

  // A column is the note itself, under the names that column's places answer
  // to. The rewriting is by literal bytes rather than by a shared constant, so
  // a page that stopped naming its places cannot satisfy this by agreeing with
  // itself.
  // The bytes the server wrote, not the document the enhancement runtime has
  // been editing since: marking a contents entry as the one being read is a
  // change this page makes to itself, and the note's own page fetched beside it
  // has had no script run over it at all.
  const comparedHTML = await served.text();
  const notePath = new URLSearchParams(PAGE.slice(PAGE.indexOf('?') + 1)).get('with');
  const alone = await (await page.request.get(`${BASE}/notes/${notePath.split('/').map(encodeURIComponent).join('/')}`)).text();
  const columnHTML = articleOf(comparedHTML, comparedHTML.indexOf('id="compare-b"'));
  const aloneHTML = articleOf(alone, 0);
  if (columnHTML === '' || aloneHTML === '') {
    broken('one of the two renderings of the second note carries no article at all');
  }
  const renamed = columnHTML
    .replaceAll(` id="${COLUMN_B_PREFIX}`, ' id="')
    .replaceAll(` href="#${COLUMN_B_PREFIX}`, ' href="#');
  if (renamed === columnHTML) {
    fail('column-is-the-note', 'the second column names none of its places, so the two notes on this page answer to one set of them');
  }
  // The mark control must know which article's qualified heading IDs to
  // remove when it records a place. This is the one article attribute that
  // intentionally differs after the existing ID and href normalization.
  const columnPrefix = ` data-question-prefix="${COLUMN_B_PREFIX}"`;
  const alonePrefix = ' data-question-prefix=""';
  if (!renamed.includes(columnPrefix) || !aloneHTML.includes(alonePrefix)) {
    fail('column-is-the-note', 'the per-column mark prefix does not match the IDs of that reading');
  }
  // A column has no sidebar beside it, so its contents are folded into the
  // article instead; that row is the one thing it adds to the note, and it
  // has to list what the note's own sidebar lists.
  const folded = /<div class="y-inlineaids"[^>]*>[\s\S]*?<\/details><\/div>/.exec(renamed)?.[0] ?? '';
  const sidebar = /<nav class="y-railtoc"[^>]*>[\s\S]*?<\/nav>/.exec(alone)?.[0] ?? '';
  const entries = (html) => [...html.matchAll(/<a href="#([^"]*)"(?: lang="[^"]*")? data-level="(\d)">([^<]*)<\/a>/g)].map((m) => `${m[1]}|${m[2]}|${m[3]}`);
  if (folded === '' || sidebar === '' || JSON.stringify(entries(folded)) !== JSON.stringify(entries(sidebar))) {
    fail('column-is-the-note', `the column's folded contents ${JSON.stringify(entries(folded))} are not what the note's own sidebar lists ${JSON.stringify(entries(sidebar))}`);
  }
  // A note that stands alone can also keep the reader's own marks, and a column
  // keeps none: the page of the note adds the attributes the script reads them
  // by, the toolbar and the line they are changed in, and a button that writes a
  // thought in the margin, above a closed question and at the foot, where a
  // column offers the link that starts a note from a template. It also ends on
  // the control that says the note is finished, which a page of two notes has no
  // single one for. A column says beside a section's button what the note's page
  // draws there. That is all it adds, and it is taken out of both before they are
  // compared.
  const withoutOwnMarks = (html) => html
    .replace(/ data-marks-cite="[^"]*"/, '')
    .replace(/ data-marks-endpoint="[^"]*" data-marks-path="[^"]*" data-marks-strings="[^"]*"/, '')
    .replace(/<div class="y-mbar" role="toolbar"[^>]*data-marks-toolbar hidden>[\s\S]*?<\/div><div class="y-mstatus"[^>]*data-marks-status data-idle>[\s\S]*?<\/svg><\/button><\/div>/, '')
    .replace(/<button type="button" class="y-margin__act" data-section-thought [^>]*><\/button>/g, '')
    .replace(/<a class="y-margin__act" href="\/thought\/[^"]*" aria-label="[^"]*" data-text="[^"]*"><\/a>/g, '')
    .replace(/<div class="y-finish" [^>]*>[\s\S]*?<\/button>[\s\S]*?<\/div>/, '')
    .replace(/(<p class="y-predict"[^>]*>[^<]*)<(a|button) [^>]*>[^<]*<\/\2>/g, '$1')
    .replace(/<button type="button" class="y-colophon__door" [^>]*data-section-thought[^>]*>[^<]*<\/button>/g, '')
    .replace(/<time class="y-margin__date" data-section-date[^>]*><\/time>/g, '')
    .replace(/<p class="y-reply y-margin__said"[^>]*>\s*<\/p>/g, '')
    .replace(/\s+</g, ' <');
  if (withoutOwnMarks(renamed.replace(folded, '').replace(columnPrefix, alonePrefix)) !== withoutOwnMarks(nestedArticle(aloneHTML))) {
    fail('column-is-the-note', 'the second column is not what the note reads as on its own page');
  }

  // Levelling is the one thing here a script does, and it answers the press
  // rather than moving anything by itself.
  const toggle = page.locator('[data-compare-align]');
  if ((await toggle.count()) !== 1) {
    broken('the page draws no levelling control, so its behaviour cannot be judged');
  }
  // The first column is parked at its last heading and the second put back to
  // the top, so the two are demonstrably apart before the control is pressed.
  const apart = await page.evaluate(() => {
    const a = document.getElementById('compare-a');
    const b = document.getElementById('compare-b');
    b.scrollTop = 0;
    const headings = [...a.querySelectorAll('.y-prose [data-level]')];
    if (headings.length === 0) return { headings: 0, above: 0 };
    a.scrollTop += headings[headings.length - 1].getBoundingClientRect().top - 72;
    return {
      headings: headings.length,
      above: headings.filter((heading) => heading.getBoundingClientRect().top <= 80).length,
    };
  });
  if (apart.headings === 0 || apart.above === 0) {
    broken(`the first note has ${apart.headings} headings and ${apart.above} of them above the reading line, so there is no place to level the other column to`);
  }
  await toggle.click();
  const levelled = await page.evaluate(() => ({
    pressed: document.querySelector('[data-compare-align]').getAttribute('aria-pressed'),
    other: document.getElementById('compare-b').scrollTop,
  }));
  if (levelled.pressed !== 'true') {
    fail('align-levels-the-columns', `the levelling control reports aria-pressed=${levelled.pressed} after being pressed`);
  }
  if (levelled.other === 0) {
    fail('align-levels-the-columns', 'pressing the levelling control left the second column where it was, so the two are still apart');
  }

  // Each note's contents list marks where that note is being read. The columns
  // are put back on their own and taken to different places first, because a
  // mark computed across both would still look right while they are level.
  await toggle.click();
  const released = await page.evaluate(() => document.querySelector('[data-compare-align]').getAttribute('aria-pressed'));
  if (released !== 'false') {
    fail('align-levels-the-columns', `the levelling control reports aria-pressed=${released} after a second press, so it cannot be let go of`);
  }
  const reading = await page.evaluate(() => {
    const a = document.getElementById('compare-a');
    const b = document.getElementById('compare-b');
    b.scrollTop = 0;
    const headings = [...a.querySelectorAll('.y-prose [data-level]')];
    a.scrollTop += headings[headings.length - 1].getBoundingClientRect().top - 72;
    return { a: a.scrollTop, b: b.scrollTop };
  });
  if (reading.a === reading.b) {
    broken(`both columns are at ${reading.a}px, so a mark taken from the wrong one would read as right`);
  }
  // The mark is recomputed from an observer, which answers after the scroll
  // rather than during it.
  await page.waitForTimeout(200);
  const marks = await page.evaluate(() => [...document.querySelectorAll('[data-note-column]')].map((column) => {
    const marked = [...column.querySelectorAll('.y-toc__list a[aria-current="location"]')];
    return {
      id: column.id,
      lists: column.querySelectorAll('.y-toc__list').length,
      marked: marked.length,
      strayed: marked.filter((link) => {
        const heading = document.getElementById(decodeURIComponent(link.getAttribute('href').slice(1)));
        return !heading || heading.closest('[data-note-column]') !== column;
      }).length,
    };
  }));
  for (const column of marks) {
    if (column.lists === 0) {
      broken(`${column.id} draws no contents list, so there is no mark to judge`);
    }
    if (column.marked === 0) {
      fail('contents-mark-stays-in-its-column', `nothing is marked as being read in ${column.id}, so the one mark this page holds is answering for the other note`);
    }
    if (column.strayed > 0) {
      fail('contents-mark-stays-in-its-column', `${column.strayed} marked entries in ${column.id} name a heading outside it`);
    }
  }

  // One note in view at a time, the page moving only downwards, and the other
  // note one keyboard press away.
  await page.setViewportSize({ width: 390, height: 780 });
  await page.evaluate(() => { window.scrollTo(0, 0); });
  const narrow = { a: await boxOf(columnA), b: await boxOf(columnB) };
  if (Math.abs(narrow.a.left - narrow.b.left) > 1 || narrow.a.top >= narrow.b.top) {
    fail('narrow-tabs-switch-columns', `caught: narrow columns are not stacked in note order: ${JSON.stringify(narrow)}`);
  }
  const sideways = await page.evaluate(() => ({
    scrollWidth: document.documentElement.scrollWidth,
    innerWidth: window.innerWidth,
  }));
  if (sideways.scrollWidth > sideways.innerWidth) {
    fail('narrow-no-sideways-scroll', `the page is ${sideways.scrollWidth}px wide in a ${sideways.innerWidth}px window, so the reader has to scroll sideways`);
  }

  const reached = await page.evaluate(() => {
    const tabs = [...document.querySelectorAll('.y-compare__tabs a')];
    return tabs.filter((tab) => tab.getBoundingClientRect().width > 0).length;
  });
  if (reached !== 2) {
    fail('narrow-tabs-switch-columns', `${reached} of the two links to the columns are drawn, so the other note cannot be reached`);
  }
  // From the top of the document, so what is measured is how far into the page
  // a reader has to tab rather than wherever the pointer left the focus. The
  // walk starts where the last focus was and wraps round the page, so the count
  // is the page's own stops plus the header's, and the bound has room for the
  // header's.
  await page.evaluate(() => { document.activeElement?.blur(); });
  let guard = 0;
  let here = '';
  while (guard < 48 && here !== '#compare-b') {
    await page.keyboard.press('Tab');
    here = await page.evaluate(() => document.activeElement?.getAttribute('href') || '');
    guard += 1;
  }
  if (here !== '#compare-b') {
    fail('narrow-tabs-switch-columns', `${guard} presses of Tab from the top of the page never reached the link to the other note`);
  }
  await page.keyboard.press('Enter');
  const landed = await page.evaluate(() => {
    const strip = document.querySelector('.y-compare__tabs').getBoundingClientRect().bottom;
    return { strip, note: document.getElementById('compare-b').getBoundingClientRect().top };
  });
  if (landed.note > 200 || landed.note < landed.strip - 2) {
    fail('narrow-tabs-switch-columns', `pressing the link left the other note at ${Math.round(landed.note)}px, want it just under the strip, which ends at ${Math.round(landed.strip)}px`);
  }

  await context.close();
  console.log('PASS compare-columns: two columns beside one another each move alone, the page has one comparison heading, the second is the nested note itself, levelling answers the press, each contents list marks its own note, and at 390px one note is in view with the other a keyboard press away');
} catch (err) {
  if (err instanceof NotApplied) {
    console.error(err.message);
    console.log(`MUTATE-RESULT: not-applied ${MUTATE}`);
    process.exitCode = 2;
  } else if (err instanceof LockFired) {
    console.error(err.message);
    if (MUTATE) {
      const { target } = MUTATIONS[MUTATE];
      if (err.site === target) console.log(`MUTATE-RESULT: caught ${MUTATE}`);
      else console.error(`no catch: ${MUTATE} targets ${target}, but ${err.site} fired first`);
    }
    process.exitCode = 1;
  } else if (err instanceof ProbeBroken) {
    console.error(err.message);
    process.exitCode = 1;
  } else {
    console.error(err);
    process.exitCode = 1;
  }
} finally {
  await browser.close();
}
