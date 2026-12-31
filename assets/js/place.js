// Where the reader is on a page, decided once: the bookmark, the place a note
// reopens at, the copied path, the contents list and the running head all ask
// here.
//
// The reader is taken to be reading at the reading line, a little below the
// header that stays over the text. A place is the last anchor at or above that
// line and the distance from it down to the line, so it survives a change of
// text size, of typeface and of what the author added above it.
//
// Each function takes the scroller it is asked about. That is the document,
// except where two notes stand side by side and each column scrolls by itself.

const page = () => document.scrollingElement ?? document.documentElement;

// scrollerOf is what scrolls the text a contents list belongs to.
export function scrollerOf(column) {
  return column instanceof Element && getComputedStyle(column).overflowY !== 'visible' ? column : page();
}

const edgeOf = (scroller) => (scroller === page() ? 0 : scroller.getBoundingClientRect().top);

// How far below the header a link to a section puts the heading (--header-clearance).
const LANDS_BELOW = 16;

const anchorsIn = (scroller) => scroller.querySelectorAll('.y-article .y-prose [data-mark-anchor]');

function sectionGap(scroller) {
  const article = scroller.querySelector('.y-article') ?? document.documentElement;
  return Number.parseFloat(getComputedStyle(article).getPropertyValue('--sp-h2')) || LANDS_BELOW;
}

// geometry is what the reading line depends on: how far under the scroller's
// top edge it stands, the scroller's height, how far it scrolls, and the
// scroll it moves down from.
function geometry(scroller) {
  // Once the preceding text has scrolled behind the header, the blank
  // space leading to the next section belongs to that section.
  const header = document.querySelector('.y-header')?.offsetHeight ?? 0;
  const under = header + sectionGap(scroller);
  const view = scroller === page() ? window.innerHeight : scroller.clientHeight;
  const range = Math.max(0, scroller.scrollHeight - view);
  // Below the last scroll that brings a section up to the line, but never in
  // less than half the view. Otherwise a small scroll can skip a heading
  // followed immediately by its first subheading.
  let from = 0;
  let short = false;
  for (const anchor of anchorsIn(scroller)) {
    if (anchor.getClientRects().length === 0) continue;
    const top = depthOf(anchor, scroller);
    if (top - under > range) short = true;
    else from = Math.max(from, top - header);
  }
  return { header, under, view, range, from: short ? Math.max(0, Math.min(from, range - view / 2)) : range };
}

// readingLine is how far below the scroller's top edge the line is now. Short
// sections at the end can never be scrolled up to the line under the header,
// so past the last one that can, the line moves down with the scroll, and it is
// at the bottom where the text ends.
function readingLine(scroller, { under, view, range, from }) {
  if (scroller.scrollTop <= from) return under;
  return under + (scroller.scrollTop - from) / (range - from) * (view - under);
}

// topForPoint is the scroll that puts the reading line on a point of the text,
// readingLine run the other way, or the nearest there is.
function topForPoint(point, scroller) {
  const { under, view, range, from } = geometry(scroller);
  const plain = point - under;
  if (plain <= from) return Math.max(0, plain);
  if (from === range) return range;
  const slope = (view - under) / (range - from);
  return Math.min(range, (plain + from * slope) / (1 + slope));
}

// Between sections the rule starts the new section. Keep the introduction
// until the first heading itself reaches the line.
function startOf(element) {
  const row = element.parentElement;
  return (row?.matches('.y-sect ~ .y-sect') ? row : element).getBoundingClientRect().top;
}

const depthOf = (element, scroller) => startOf(element) - edgeOf(scroller) + scroller.scrollTop;

// topFor is the scroll that puts the reading line that far below the element.
export function topFor(element, below = 0, scroller = page()) {
  return topForPoint(depthOf(element, scroller) + below, scroller);
}

// lastRead is the lowest of the elements at or above the reading line, or null.
// One inside a closed part of the note has no place on the page. While the
// scroller is still where a link to one of them put it, it is that one.
export function lastRead(elements, scroller = page(), layout = geometry(scroller)) {
  const named = document.querySelector(':target');
  if (named && [...elements].includes(named)) {
    // The browser lands on the fragment itself, not the section rule.
    const top = named.getBoundingClientRect().top - edgeOf(scroller) + scroller.scrollTop;
    const landed = Math.min(layout.range, top - layout.header - LANDS_BELOW);
    if (Math.abs(scroller.scrollTop - landed) <= 1) return named;
  }
  const line = edgeOf(scroller) + readingLine(scroller, layout) + 0.5;
  let last = null;
  let lastTop = Number.NEGATIVE_INFINITY;
  for (const element of elements) {
    if (element.getClientRects().length === 0) continue;
    const top = startOf(element);
    if (top <= line && top > lastTop) {
      last = element;
      lastTop = top;
    }
  }
  return last;
}

// anchorAtReadingLine is the anchor the place is kept against, or null above
// the first.
export const anchorAtReadingLine = () => lastRead(anchorsIn(page()));

// textScale is how much larger the text is drawn than at its middle size, which
// a depth is kept at: a page of larger lines is that much longer.
const textScale = () => (Number.parseFloat(getComputedStyle(document.querySelector('.y-article .y-prose')).fontSize) || 17) / 17;

// Scale the prose past a heading, leaving its leading space alone.
// Scaling the gap and the padding as well can hide the title on resize.
function scaleDepth(anchor, depth, scale) {
  if (!anchor) return depth * scale;
  const leading = sectionGap(page()) + anchor.getBoundingClientRect().top - startOf(anchor);
  const fixed = Math.min(depth, leading);
  return fixed + (depth - fixed) * scale;
}

// placeAtReadingLine is the place to keep. With no anchor above the line it
// keeps the depth alone.
export function placeAtReadingLine() {
  const scroller = page();
  const layout = geometry(scroller);
  const point = scroller.scrollTop + readingLine(scroller, layout);
  const anchor = lastRead(anchorsIn(scroller), scroller, layout);
  const depth = anchor ? point - depthOf(anchor, scroller) : point;
  const saved = scaleDepth(anchor, depth, 1 / textScale());
  return { anchor: anchor?.id ?? '', offset: Math.max(0, Math.round(saved)) };
}

// windowTopFor is where the window has to be for the reading line to stand on a
// kept place, or null where the note no longer has the anchor, or has it
// closed: a depth measured from nothing is an unrelated place.
export function windowTopFor({ anchor, offset }) {
  if (anchor === '') return topForPoint(offset * textScale(), page());
  const anchors = [...anchorsIn(page())].filter((one) => one.getClientRects().length > 0);
  const at = anchors.findIndex((one) => one.id === anchor);
  if (at === -1) return null;

  // Reflow or an edit can shorten the section. Keep its last lines in
  // view instead of reopening inside a different section.
  let depth = scaleDepth(anchors[at], offset, textScale());
  const next = anchors[at + 1];
  if (next) {
    const span = startOf(next) - startOf(anchors[at]);
    if (depth >= span) depth = Math.max(0, span - sectionGap(page()));
  }
  return topFor(anchors[at], depth);
}
