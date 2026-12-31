// Keep the place a reader meant to come back to, and put them back on it when
// they return to it from the desk.
//
// What a place is, and the way back to one, are place.js's.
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
// reader's own editor, with the line of the section they are in.
//
// A note also opens where the reader last stopped in it, without their having
// pressed anything. That place is kept in this browser's own storage. It and
// the bookmark are two places and neither stands in for the other.
//
// Every word this shows comes from the page, which is where the two languages
// are decided.

import { send } from './marks-send.js';
import { anchorAtReadingLine, placeAtReadingLine, windowTopFor } from './place.js';
import { forgetPosition, lastPositionPath, positionOn, recallPosition, rememberPosition } from './positions.js';
import { pageNow, whenShownAgain } from './shown.js';

// The distance below the anchor rides on the address as a query, spent and
// removed here. The anchor itself is the fragment, so a browser running none
// of this still lands on the heading the reader stopped under.
const OFFSET_PARAM = 'at';

function readingColumn() {
  return document.querySelector('.y-article');
}

// The sentence a press earns is a small label beside the control. It is not on
// a timer: a sentence that leaves by itself is one a slow reader never got to
// read. It stays until the reader does the next thing — presses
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
    const words = (held === null ? face.dataset.markAdd : face.dataset.markMove) ?? '';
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

// sectionAt is the section the anchor stands in: the last one whose heading is
// that element or comes before it, which is how the server chose it for a note
// that already held the place. It is null where there is no such element or it
// stands above the first section.
function sectionAt(element) {
  const article = readingColumn();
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
  sectionAt(document.getElementById(anchor))?.querySelector('[data-section-bookmark]')?.removeAttribute('hidden');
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
  const place = { path: control.dataset.markPath ?? '', ...placeAtReadingLine() };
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
// browser's HTTP cache is older than the place the reader last left, and one
// restored from the back/forward cache is older still and runs nothing of its
// own. What is asked is where the place is, and the answer is drawn as the server
// draws it for a note that holds the place, or taken down where the place is in
// another note or in none.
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
  const rows = '.y-rail-left a.ui-navitem[href]';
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

// placeToOpenAt is the place kept for this note, when this document is one to
// put it back in. It is asked the three things the head script asks before the
// first frame: the setting is on, the address names no section, because a
// fragment is where the reader asked to go, and the document was opened afresh,
// because Back, Forward and a reload are put back by the browser.
function placeToOpenAt() {
  const note = readingNote();
  if (!note || !positionOn() || location.hash !== '') return null;
  const way = performance.getEntriesByType('navigation')[0];
  // The words a search result leads to are left out of location.
  if (way?.type !== 'navigate' || way.name.includes(':~:')) return null;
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
  openAt(place, reveal);
}

function openAt(place, reveal) {
  settle(
    () => {
      const top = windowTopFor(place);
      if (top !== null) window.scrollTo({ top, behavior: 'instant' });
    },
    reveal,
    () => watchStops(place),
  );
}

let watching = false;

// watchStops keeps the place the reader is at whenever they stop: after the
// window has been still for a moment, and when the page is hidden or left,
// which a reader who scrolls and closes the tab within that moment would
// otherwise lose. It starts only after the note has been put where it opens, so
// its own moving is not taken for the reader's. A note read from its top keeps
// no place, which is what a note opens at when it keeps none.
function watchStops(opening = null) {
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
    if (window.scrollY < 1) {
      forgetPosition(note.vault, note.path);
    } else {
      const place = placeAtReadingLine();
      // When a diagram above the reader grows, scroll anchoring can round
      // the move by a pixel. Saving that as progress drifts on every reopen.
      if (opening?.anchor === place.anchor && Math.abs(opening.offset - place.offset) <= 1) return;
      rememberPosition(note.vault, note.path, place);
    }
    opening = null;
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
  // A touch browser can drop its coarse-pointer layout by pagehide.
  // Capture the visible section before the outgoing page changes size.
  window.addEventListener('pageswap', keep);
  window.addEventListener('pagehide', keep);
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') keep();
  });
}

// land finishes the return to the bookmark, which the address asked for, and
// opens a note where its reader stopped when the address asked for nothing. The
// browser goes to the fragment by itself; what is left is the distance below it.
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

  let anchor = address.hash.slice(1);
  try {
    anchor = decodeURIComponent(anchor);
  } catch {
    // An address written by hand names the anchor as it stands.
  }
  openAt({ anchor, offset }, reveal);
}

// pathNow is what the copy control writes: the note's full path, then a colon
// and the line the heading of the section being read opens on in the file.
// Where there is none, or the page could not vouch for its line, the path stands
// alone: a wrong line is worse than none.
function pathNow(control) {
  const path = control.dataset.path ?? '';
  const line = sectionAt(anchorAtReadingLine())?.dataset.sourceLine;
  return line ? `${path}:${line}` : path;
}

// A refused copy leaves the path in the sentence for the reader to copy by
// hand, so it stays until they have copied it, pressed Escape, or pressed
// somewhere else. This ends whatever is waiting for that.
let byHand = null;

// copyPath writes the path to the clipboard. Nothing it does scrolls or moves
// focus: the reader pressed it from the middle of the note and is still there.
async function copyPath(control) {
  const said = control.querySelector('[data-path-said], [data-path-colophon-said]');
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
    showLastPosition();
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
        showLastPosition();
        button.focus({ preventScroll: true });
      },
    };
    say(said, said.dataset.removed, 'kept', status === 200 && json ? undo : null);
    said.querySelector('button')?.focus({ preventScroll: true });
  });
}

function showLastPosition() {
  const row = document.querySelector('[data-resume]');
  const status = row?.querySelector('[data-gone]');
  if (!status) return;
  const path = lastPositionPath(row.dataset.resume);
  const parts = path?.isWellFormed() && /\.m(?:d|arkdown)$/i.test(path) ? path.split('/') : null;
  const valid = Boolean(parts && !parts.some((part) => !part || part === '.' || part === '..'));
  const encoded = valid ? parts.map(encodeURIComponent).join('/') : '';
  const noteHref = valid ? `/notes/${encoded}` : '';
  const continueHref = document.querySelector('[data-home-continue]:not([hidden]) [data-continue-link]')?.getAttribute('href') ?? '';
  const duplicate = Boolean(noteHref && continueHref && continueHref.split(/[?#]/)[0] === noteHref);
  if (!valid || duplicate) {
    status.replaceChildren();
    delete status.dataset.path;
    row.hidden = true;
    return;
  }
  // Returning to the tab keeps focus, or the missing-file message, intact.
  if (status.dataset.path === path) return;
  status.replaceChildren();
  delete status.dataset.path;
  row.hidden = true;
  const link = document.createElement('a');
  link.href = noteHref;
  link.textContent = parts.at(-1).replace(/\.m(?:d|arkdown)$/i, '');
  link.title = path;
  link.addEventListener('click', async (event) => {
    if (event.defaultPrevented || event.button !== 0 || event.ctrlKey ||
      event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    // Only following the link discloses the path. HEAD checks the file on
    // disk without rendering the note or fetching its contents.
    const response = await fetch(`/raw/${encoded}`, {
      method: 'HEAD', cache: 'no-store', mode: 'same-origin', redirect: 'error',
      credentials: 'omit',
    }).catch(() => null);
    if (!link.isConnected) return;
    if (response?.status === 404) status.textContent = status.dataset.gone;
    else location.assign(link.href);
  });
  status.dataset.path = path;
  status.append(link);
  row.hidden = false;
}

export function initMark() {
  showLastPosition();
  land();
  recall().then(showLastPosition);
  initRemove();
  whenShownAgain(() => {
    recall().then(showLastPosition);
    drawRows();
    showLastPosition();
  });
  for (const control of document.querySelectorAll('[data-mark-control]')) {
    const button = control.querySelector('[data-mark-button]');
    if (!button) continue;
    let pending = false;
    button.addEventListener('click', async () => {
      if (pending) return;
      pending = true;
      try {
        await keep(control);
      } finally {
        pending = false;
      }
    });
  }
  for (const control of document.querySelectorAll('[data-path-control]')) {
    control.querySelector('[data-path-button]')?.addEventListener('click', () => {
      copyPath(control);
    });
  }
  for (const control of document.querySelectorAll('[data-path-colophon-control]')) {
    control.querySelector('[data-path-colophon-button]')?.addEventListener('click', () => {
      copyPath(control);
    });
  }
}
