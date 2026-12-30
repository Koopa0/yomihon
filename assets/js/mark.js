// Keep the place a reader meant to come back to, and put them back on it when
// they return to it from the desk.
//
// Both halves are here because they are one agreement about what a position
// is: the id of the nearest anchor above the top of the window, and how far
// below it the window sits. A pixel alone would not survive a change of text
// size or typeface, and a mark is meant to survive days.
//
// A page is drawn from the place the server held when it was made, and a page
// the browser shows again is older than that. So the place is also read back
// from the server whenever a page is shown, and drawn as it is now.
//
// The control exists only where this runs, which is why the page hides it
// until this file marks the document. What it sends is where the window is,
// and a browser with no script has no such thing to send.
//
// A reading page draws it once, in the header row. This finds every control
// there is and reads each one's own words, so a face added to some other part of
// the page needs nothing here.
//
// Beside it in the row is the control that copies the note's path for the
// reader's own editor, with the line of the section they are in. That section
// is asked at the reading line under the header. The bookmark still asks at the
// top of the window: the anchor a place is kept against and the distance kept
// below it are one agreement, and moving the anchor alone would put a reader
// back somewhere else.
//
// A note also opens where the reader last stopped in it, without their having
// pressed anything. That place is kept in this browser's own storage, against
// the section the reading line is in, and is put back by the same agreement the
// bookmark's is: an anchor and a distance below it, here measured at the
// reading line rather than at the top of the window, with the line's own
// movement in the last screen run the other way so the window comes back where
// it was. The bookmark and this are two places and neither stands in for the
// other.
//
// Every word this shows comes from the page, which is where the two languages
// are decided.

import { send } from './marks-send.js';
import { forgetPosition, positionOn, recallPosition, rememberPosition } from './positions.js';
import { pageNow, whenShownAgain } from './shown.js';

// The distance below the anchor rides on the address as a query, spent and
// removed here. The anchor itself is the fragment, so a browser running none
// of this still lands on the heading the reader stopped under.
const OFFSET_PARAM = 'at';

function readingColumn() {
  return document.querySelector('.y-article');
}

// documentTop is where an element sits measured from the top of the document,
// which is the frame the stored offset is in. A rectangle alone is measured
// from the top of the window and moves as the page scrolls.
function documentTop(element) {
  return Math.round(element.getBoundingClientRect().top + window.scrollY);
}

// The reading line is where the reader's eyes are taken to be. The header stays
// over the top of the window, so the text being read starts under it, and the
// line is set this far below its lower edge.
const READING_LINE_BELOW_HEADER = 24;

// readingGeometry is what the reading line depends on: its distance under the
// header, the window's height, and how far the document scrolls.
function readingGeometry() {
  const header = document.querySelector('.y-header');
  const under = Math.max(0, header?.getBoundingClientRect().bottom ?? 0) + READING_LINE_BELOW_HEADER;
  const scroller = document.scrollingElement ?? document.documentElement;
  const view = window.innerHeight;
  return { under, view, range: Math.max(0, scroller.scrollHeight - view) };
}

// readingLineAt is the reading line's distance from the top of the window when
// the window is scrolled to top. In the last screen of the document it moves
// down with the scroll, evenly, and is at the bottom of the window where the
// document ends: a short section at the end can never be scrolled up to the
// line under the header, and would otherwise never be the one being read.
function readingLineAt(top, { under, view, range } = readingGeometry()) {
  const left = range - top;
  if (left >= view) return under;
  return under + (1 - Math.max(0, left) / view) * (view - under);
}

function readingLine() {
  return readingLineAt(window.scrollY);
}

// scrollForPoint is the window top that puts the reading line on a point of the
// document, which is readingLineAt run the other way: the point the line is on
// grows with the top, so there is one answer. Above the last screen the line
// stands a fixed distance down and the answer is that distance back from the
// point. Inside it the line moves, along a straight line, and the answer is
// solved from that line. Asked for a point the document does not reach, it
// answers the nearest top there is.
function scrollForPoint(point) {
  const { under, view, range } = readingGeometry();
  const plain = point - under;
  if (plain <= range - view) return Math.max(0, plain);
  // The line moves this far down for each pixel scrolled in the last screen.
  const slope = Math.max(0, (view - under) / view);
  return Math.min(range, Math.max(0, (point - view + range * slope) / (1 + slope)));
}

// lastAnchorAbove is the last anchor in the rendered body at or above the
// point of the document at point, and where it sits; none where there is no
// such anchor.
function lastAnchorAbove(point) {
  const article = readingColumn();
  let anchor = '';
  let anchorTop = Number.NEGATIVE_INFINITY;
  if (article) {
    for (const element of article.querySelectorAll('.y-prose [id]')) {
      if (!element.hasAttribute('data-mark-anchor')) continue;
      // A closed part of the note has IDs but no position in the document.
      if (element.getClientRects().length === 0) continue;
      const elementTop = documentTop(element);
      if (elementTop <= point && elementTop > anchorTop) {
        anchor = element.id;
        anchorTop = elementTop;
      }
    }
  }
  return { anchor, anchorTop };
}

// positionNow is the place to keep: the last anchor at or above the top of the
// window in the rendered body, and the distance from it down to that top. A
// position with no anchor above it keeps the distance alone, which is
// the weaker promise a pixel can make and the only one available there.
function positionNow() {
  const top = Math.max(0, Math.round(window.scrollY));
  const { anchor, anchorTop } = lastAnchorAbove(top);
  if (anchor === '') return { anchor: '', offset: top };
  return { anchor, offset: Math.max(0, top - anchorTop) };
}

// The sentence a press earns is a small label beside the control. It is not on
// a timer: a sentence that leaves by itself is one a slow reader never got to
// read (D93, D94). It stays until the reader does the next thing — presses
// anywhere, or a key — and that action takes it away, the way a reader's next
// move ends any reply.
const saidUntil = new WeakMap();

// The way back from the last change of the bookmark, for as long as the page
// still offers it.
let undoOffered = null;

// hush empties a sentence at once, with whatever was waiting to empty it.
function hush(said) {
  saidUntil.get(said)?.abort();
  saidUntil.delete(said);
  if (undoOffered?.said === said) undoOffered = null;
  said.textContent = '';
  delete said.dataset.replyTone;
}

// answersReply is whether an event is the reader reaching for the button a
// sentence offers rather than doing the next thing: a press or a key on it, the
// Tab that walks to it, or a key held down for a chord, undo's own among them.
function answersReply(said, event) {
  if (!said.querySelector('button')) return false;
  if (said.contains(event.target)) return true;
  return event.type === 'keydown'
    && (event.ctrlKey || event.metaKey || ['Tab', 'Shift', 'Control', 'Meta', 'Alt'].includes(event.key));
}

export function lapse(said) {
  saidUntil.get(said)?.abort();
  const next = new AbortController();
  saidUntil.set(said, next);
  // The press that earned the sentence is still being dispatched while it is
  // written, so the listeners start on the next task: the next action is the
  // reader's next one, not this one arriving at the document.
  setTimeout(() => {
    if (next.signal.aborted) return;
    const end = (event) => {
      if (!answersReply(said, event)) hush(said);
    };
    document.addEventListener('pointerdown', end, { signal: next.signal });
    document.addEventListener('keydown', end, { signal: next.signal });
  });
}

// The row's sentences hang in one place, so the one a press earns takes the
// place of any other still there.
function quietRow(except) {
  for (const said of document.querySelectorAll('.y-header .y-reply')) {
    if (said !== except && said.textContent !== '') hush(said);
  }
}

// drawHeld draws the bookmark as it is kept now, held, which is null where there
// is none: every face of the control says what a press on it does and whether the
// bookmark is in this note, and the section that holds it wears its mark, the way
// the server draws them.
function drawHeld(held) {
  let here = false;
  for (const face of document.querySelectorAll('[data-mark-control]')) {
    here = held !== null && held.path === face.dataset.markPath;
    face.toggleAttribute('data-mark-kept', here);
    const button = face.querySelector('[data-mark-button]');
    const label = face.querySelector('[data-mark-label]');
    const words = (held === null ? face.dataset.markAdd : face.dataset.markMove) ?? '';
    if (label) label.textContent = words;
    if (!button) continue;
    button.setAttribute('aria-label', words);
    button.title = words;
    if (here) button.setAttribute('aria-description', face.dataset.markHere ?? '');
    else button.removeAttribute('aria-description');
  }
  showPlace(here ? held.anchor : '');
}

// say writes what a press did beside the control, in a tone, and offers undo, the
// way back from it, where there is one.
function say(said, words, tone, undo = null) {
  if (!said) return;
  quietRow(said);
  hush(said);
  if (!words) return;
  said.dataset.replyTone = tone;
  said.textContent = words;
  if (undo) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'y-reply__act';
    button.textContent = undo.label;
    button.addEventListener('click', undoBookmark);
    said.append(' ', button);
    undoOffered = { said, run: undo.run };
  }
  lapse(said);
}

// undoBookmark takes back the change of the bookmark the page still offers to
// take back, and answers whether there was one.
export function undoBookmark() {
  if (!undoOffered) return false;
  const { run } = undoOffered;
  undoOffered = null;
  run();
  return true;
}

// sectionAt is the section the element with the id anchor stands in: the last
// one whose heading is that element or comes before it, which is how the server
// chose it for a note that already held the place. It is null where there is no
// such element or it stands above the first section.
function sectionAt(anchor) {
  const article = readingColumn();
  const element = anchor ? document.getElementById(anchor) : null;
  if (!article || !element) return null;
  let held = null;
  for (const section of article.querySelectorAll('.y-prose .y-sect')) {
    const heading = section.firstElementChild;
    if (heading !== element && !(heading.compareDocumentPosition(element) & Node.DOCUMENT_POSITION_FOLLOWING)) break;
    held = section;
  }
  return held;
}

// showPlace draws the mark of the place kept in the margin of the section that
// holds it, and takes it off every other: a reader keeps one place, so the page
// shows one.
function showPlace(anchor) {
  const article = readingColumn();
  if (!article) return;
  for (const label of article.querySelectorAll('[data-section-bookmark]')) label.hidden = true;
  sectionAt(anchor)?.querySelector('[data-section-bookmark]')?.removeAttribute('hidden');
}

// How many times this document has kept a place. A reading of where the place is
// that began before a press is older than the press, and is not drawn after it.
let presses = 0;

// change asks the server for one change of the bookmark and answers what it said,
// with status 0 where nothing was heard. A press on it is counted.
async function change(method, endpoint, body) {
  presses += 1;
  try {
    return await send(method, endpoint, body);
  } catch {
    return { status: 0, json: null };
  }
}

async function keep(control) {
  const said = control.querySelector('[data-mark-said]');
  const place = { path: control.dataset.markPath ?? '', ...positionNow() };
  const { status, json } = await change('PUT', control.dataset.markEndpoint ?? '', { ...place, identity: control.dataset.markIdentity ?? '' });
  if (status !== 200) {
    say(said, control.dataset.markFailed, 'refused');
    return;
  }
  drawHeld(place);
  drawRows();
  say(said, json?.previous ? control.dataset.markMoved : control.dataset.markSaved, 'kept', wayBack(control, said, json));
}

const wayBack = (control, said, made) => ({
  label: control.dataset.markUndo ?? '',
  run: () => takeBack(control, said, made),
});

// takeBack undoes a press: the bookmark it replaced is put back, and where it
// replaced none the one it added is removed. Either happens only while the
// bookmark is still the one that press kept, so an undo pressed late does not
// take away a place another page has kept since.
async function takeBack(control, said, made) {
  const endpoint = control.dataset.markEndpoint ?? '';
  const focused = said.contains(document.activeElement);
  const previous = made?.previous ?? null;
  let answer;
  if (previous) {
    answer = await change('PUT', endpoint, { ...previous, replaces: made.bookmark.at });
  } else {
    const held = await bookmarkNow(endpoint);
    if (held === undefined) answer = { status: 0 };
    else answer = held?.at === made?.bookmark?.at ? await change('DELETE', endpoint) : { status: 409 };
  }
  // The button that was pressed goes with its sentence, so a reader on the
  // keyboard is put on the control it stood beside.
  if (focused) control.querySelector('[data-mark-button]')?.focus({ preventScroll: true });
  if (answer.status === 200) {
    drawHeld(previous);
    drawRows();
    say(said, previous ? control.dataset.markRestored : control.dataset.markRemoved, 'kept');
  } else {
    // One that did not reach the server can be pressed again.
    const elsewhere = answer.status === 409;
    say(said, elsewhere ? control.dataset.markElsewhere : control.dataset.markFailed, 'refused', elsewhere ? null : wayBack(control, said, made));
    recall();
  }
}

// bookmarkNow asks the server where the bookmark is: null where there is none,
// and undefined where it could not be asked.
async function bookmarkNow(endpoint) {
  try {
    const { status, json } = await send('GET', endpoint);
    if (status === 204) return null;
    return status === 200 ? json : undefined;
  } catch {
    return undefined;
  }
}

// recall draws the place as the server holds it now. A page is drawn from the
// file as it stood when the page was made, so one that is shown again from the
// browser's HTTP cache, or fetched ahead of the visit, is older than the place
// the reader last left, and one restored from the back/forward cache is older
// still and runs nothing of its own. What is asked is where the place is, and the
// answer is drawn as the server draws it for a note that holds the place, or taken
// down where the place is in another note or in none.
//
// A page that cannot be answered keeps what it was drawn with, which is what the
// server last knew.
async function recall() {
  const face = document.querySelector('[data-mark-control]');
  const endpoint = face?.dataset.markEndpoint;
  if (!endpoint) return;
  const asked = presses;
  const held = await bookmarkNow(endpoint);
  if (held === undefined || presses !== asked) return;
  drawHeld(held);
}

// drawRows puts the bookmark on the row of the note that holds it, in the lists
// beside the page, and takes it off every other.
async function drawRows() {
  const rows = '.y-shell2__left a.ui-navitem[href]';
  if (!document.querySelector(rows)) return;
  const now = await pageNow();
  if (!now) return;
  const signs = new Map([...now.querySelectorAll(rows)].map((row) => [row.getAttribute('href'), row.querySelector('.y-bookmark')]));
  for (const row of document.querySelectorAll(rows)) {
    const sign = signs.get(row.getAttribute('href'));
    const drawn = row.querySelector('.y-bookmark');
    if (drawn && !sign) drawn.remove();
    if (sign && !drawn) row.insertBefore(document.importNode(sign, true), row.querySelector('.ui-navitem__count'));
  }
}

// afterBrowserPlacement calls back once the browser has finished moving the
// window to the address's fragment. It does that on its own, when the document
// has been parsed, which is after this file first runs, and a page placed
// before the move is moved off its place by it. DOMContentLoaded is dispatched
// just ahead of the move, so what a task queued from it does comes after; the
// load event is the latest this waits, for a document whose parsing was over
// before this file ran.
function afterBrowserPlacement(then) {
  let called = false;
  const once = () => {
    if (called) return;
    called = true;
    then();
  };
  if (document.readyState === 'complete') {
    setTimeout(once);
    return;
  }
  document.addEventListener('DOMContentLoaded', () => setTimeout(once), { once: true });
  window.addEventListener('load', once, { once: true });
}

// settle puts the window where apply puts it and reveals the column, in the
// order that leaves nothing seen at a wrong place. The placing waits for the
// browser to have finished its own move, and the column is revealed in the same
// task: the first frame the reader sees is then already at the place. The two
// later placements stay because the page can still change height after that, and
// they correct the place without anything having been seen at the wrong one;
// done is called after the last of them, when the window is where it will stay
// until the reader moves it.
function settle(apply, reveal, done) {
  afterBrowserPlacement(() => {
    apply();
    reveal();
  });
  // The column's own measurements settle a frame or two after this file first
  // runs — a web font arrives, a diagram takes its height — and a position
  // applied before that lands against a page that has since moved.
  requestAnimationFrame(() => {
    requestAnimationFrame(() => {
      apply();
      done();
    });
  });
  window.addEventListener(
    'pagereveal',
    () => {
      apply();
    },
    { once: true },
  );
}

// The note this document is, as the browser keeps a reader's place in it, or
// null where the document is not a note. The page names both halves on the root
// for the head script, which has to ask before the column is painted.
function readingNote() {
  const root = document.documentElement;
  const vault = root.dataset.noteVault;
  const path = root.dataset.notePath;
  return vault && path ? { vault, path } : null;
}

// How long the reader has to have stopped before the place is written. A place
// written mid-scroll is replaced by the next, so this only spares the storage.
const STOPPED_FOR = 400;

// placeAtReadingLine is the place to keep for a note: the last anchor at or
// above the reading line, and the distance from it down to the line. The
// bookmark asks at the top of the window; this is the section the reader's eyes
// are in. A line with no anchor above it keeps its depth alone, the weaker
// promise a pixel can make.
function placeAtReadingLine() {
  const point = Math.round(window.scrollY + readingLine());
  const { anchor, anchorTop } = lastAnchorAbove(point);
  if (anchor === '') return { anchor: '', offset: point };
  return { anchor, offset: Math.max(0, point - anchorTop) };
}

// windowTopFor is where the window has to be for the reading line to stand on a
// kept place, or null where the note no longer has the section the place was
// kept against, or has it closed. A depth measured from nothing would drop the
// reader at an unrelated place, so such a note opens at its top.
function windowTopFor({ anchor, offset }) {
  if (anchor === '') return scrollForPoint(offset);
  const element = document.getElementById(anchor);
  const prose = readingColumn()?.querySelector('.y-prose');
  if (!element || !prose?.contains(element) || !element.hasAttribute('data-mark-anchor')) return null;
  if (element.getClientRects().length === 0) return null;
  return scrollForPoint(documentTop(element) + offset);
}

// placeToOpenAt is the place kept for this note, when this document is one to
// put it back in. It is asked the three things the head script asks before the
// first frame: the setting is on, the address names no section, because a
// fragment is where the reader asked to go, and the document was opened afresh,
// because Back, Forward and a reload are put back by the browser.
function placeToOpenAt() {
  const note = readingNote();
  if (!note || !positionOn() || location.hash !== '') return null;
  if (performance.getEntriesByType('navigation')[0]?.type !== 'navigate') return null;
  return recallPosition(note.vault, note.path);
}

// openWhereStopped puts a note where the reader last stopped in it. A note with
// no place to open at is only revealed, which the head script has not held back
// for it either.
function openWhereStopped(reveal) {
  const place = placeToOpenAt();
  if (place === null) {
    reveal();
    watchStops();
    return;
  }
  settle(
    () => {
      const top = windowTopFor(place);
      if (top !== null) window.scrollTo({ top, behavior: 'instant' });
    },
    reveal,
    watchStops,
  );
}

let watching = false;

// watchStops keeps the place the reader is at whenever they stop: after the
// window has been still for a moment, and when the page is hidden or left,
// which a reader who scrolls and closes the tab within that moment would
// otherwise lose. It starts only after the note has been put where it opens, so
// its own moving is not taken for the reader's. A note read from its top keeps
// no place, which is what a note opens at when it keeps none.
function watchStops() {
  const note = readingNote();
  if (watching || !note) return;
  watching = true;
  let moved = false;
  let still = 0;
  const keep = () => {
    clearTimeout(still);
    if (!moved) return;
    moved = false;
    if (!positionOn()) return;
    if (window.scrollY < 1) forgetPosition(note.vault, note.path);
    else rememberPosition(note.vault, note.path, placeAtReadingLine());
  };
  window.addEventListener(
    'scroll',
    () => {
      moved = true;
      clearTimeout(still);
      still = setTimeout(keep, STOPPED_FOR);
    },
    { passive: true },
  );
  window.addEventListener('pagehide', keep);
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') keep();
  });
}

// land finishes the return to a kept place the address asked for, and opens a
// note where its reader stopped when the address asked for nothing. The browser
// goes to the fragment by itself; what is left is the distance below it,
// measured from the same anchor the mark was taken against.
//
// The head script held the column out of sight for this document, so every way
// out of here reveals it. The distance is applied once the browser has moved to
// the fragment, and the column is revealed in the same task: the first frame
// the reader sees is then already at the place, where revealing it as soon as
// this file ran showed the heading for a frame and then moved.
//
// The query is spent whatever happens to the number in it, so a reload after
// landing is an ordinary reading of the note rather than a second return.
function land() {
  const root = document.documentElement;
  const reveal = () => {
    delete root.dataset.arrival;
  };
  const address = new URL(location.href);
  const carried = address.searchParams.get(OFFSET_PARAM);
  if (carried === null) {
    openWhereStopped(reveal);
    return;
  }
  address.searchParams.delete(OFFSET_PARAM);
  history.replaceState(null, '', address.pathname + address.search + address.hash);

  const offset = Number(carried);
  if (!Number.isInteger(offset) || offset < 0) {
    reveal();
    watchStops();
    return;
  }

  let anchor = null;
  if (address.hash.length > 1) {
    let id = '';
    try {
      id = decodeURIComponent(address.hash.slice(1));
    } catch {
      id = address.hash.slice(1);
    }
    anchor = document.getElementById(id);
    // The note no longer carries the anchor this mark was taken against, so
    // the distance below it measures from nothing and would drop the reader at
    // an unrelated depth. A browser running none of this is left at the top of
    // the document by the same address; this leaves them there too.
    if (!anchor) {
      reveal();
      watchStops();
      return;
    }
  }
  settle(
    () => {
      window.scrollTo(0, (anchor ? documentTop(anchor) : 0) + offset);
    },
    reveal,
    watchStops,
  );
}

// pathNow is what the copy control writes: the note's full path, then a colon
// and the line its current section's heading opens on in the file. The section
// is the one that holds the last anchor at or above the reading line. Where
// there is none, or the page could not vouch for its line, the path stands
// alone: a wrong line is worse than none.
function pathNow(control) {
  const path = control.dataset.path ?? '';
  const { anchor } = lastAnchorAbove(Math.round(window.scrollY + readingLine()));
  const line = sectionAt(anchor)?.dataset.sourceLine;
  return line ? `${path}:${line}` : path;
}

// A refused copy leaves the path in the sentence for the reader to copy by
// hand, so it stays until they have copied it, pressed Escape, or pressed
// somewhere else. This ends whatever is waiting for that.
let byHand = null;

// copyPath writes the path to the clipboard. Nothing it does scrolls or moves
// focus: the reader pressed it from the middle of the note and is still there.
async function copyPath(control) {
  const said = control.querySelector('[data-path-said]');
  const value = pathNow(control);
  let copied = false;
  try {
    await navigator.clipboard.writeText(value);
    copied = true;
  } catch {
    copied = false;
  }
  if (!said) return;
  byHand?.abort();
  byHand = null;
  quietRow(said);
  hush(said);
  if (copied) {
    said.dataset.replyTone = 'kept';
    said.textContent = control.dataset.pathCopied ?? '';
    lapse(said);
    return;
  }
  const path = document.createElement('span');
  path.className = 'y-headerpath__path';
  path.translate = false;
  path.textContent = value;
  said.dataset.replyTone = 'refused';
  said.append(control.dataset.pathFailed ?? '', path);
  getSelection()?.selectAllChildren(path);
  const done = new AbortController();
  byHand = done;
  const end = () => {
    done.abort();
    if (byHand === done) byHand = null;
  };
  document.addEventListener('copy', () => {
    end();
    lapse(said);
  }, { signal: done.signal });
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape') return;
    end();
    hush(said);
  }, { signal: done.signal });
  document.addEventListener('pointerdown', (event) => {
    if (said.contains(event.target) || control.contains(event.target)) return;
    end();
    hush(said);
  }, { signal: done.signal });
}

// initRemove gives the desk's way back a control that removes the bookmark, and
// the way back from that. The plate stays in the page, hidden, while the undo is
// offered, so putting the bookmark back shows it again as it was.
function initRemove() {
  const plate = document.querySelector('[data-home-continue]');
  const button = plate?.querySelector('[data-bookmark-remove]');
  const said = document.querySelector('[data-bookmark-removed]');
  if (!button || !said) return;
  const endpoint = said.dataset.bookmarkEndpoint ?? '';
  button.addEventListener('click', async () => {
    const { status, json } = await change('DELETE', endpoint);
    if (status !== 200 && status !== 404) {
      say(said, said.dataset.failed, 'refused');
      return;
    }
    plate.hidden = true;
    const undo = {
      label: said.dataset.undo ?? '',
      run: async () => {
        const answer = await change('PUT', endpoint, { ...json, replaces: null });
        if (answer.status !== 200) {
          const elsewhere = answer.status === 409;
          say(said, elsewhere ? said.dataset.elsewhere : said.dataset.failed, 'refused', elsewhere ? null : undo);
          return;
        }
        hush(said);
        plate.hidden = false;
        button.focus({ preventScroll: true });
      },
    };
    say(said, said.dataset.removed, 'kept', status === 200 && json ? undo : null);
    said.querySelector('button')?.focus({ preventScroll: true });
  });
}

export function initMark() {
  land();
  recall();
  initRemove();
  whenShownAgain(() => {
    recall();
    drawRows();
  });
  for (const control of document.querySelectorAll('[data-mark-control]')) {
    const button = control.querySelector('[data-mark-button]');
    if (!button) continue;
    button.addEventListener('click', () => {
      keep(control);
    });
  }
  for (const control of document.querySelectorAll('[data-path-control]')) {
    control.querySelector('[data-path-button]')?.addEventListener('click', () => {
      copyPath(control);
    });
  }
}
