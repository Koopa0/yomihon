// Where the notes of the reader's marks stand.
//
// Below the width that has room for a margin, and in a page that runs no script,
// a note stands after the paragraph it is about, where the server drew it. Where
// the margin is there, each note is set down in it, as near the passage it
// belongs to as the ones above it allow: in the order of the text, only ever
// pushed down, never over one another or over the controls beside a heading.
//
// The one the reader is at is set first and the others go round it: a field opens
// beside the words it is about, and a note that is pressed shows its actions
// where it stands. Neither is moved by what else is in the margin.
//
// A note never leaves its place in the text. It is set in the margin by its
// position and nothing else, so the keyboard meets it where the words are: after
// the mark it is about, before whatever comes next, as in a page without script.
// A field that has focus, and what is typed in it, is not touched by the move.
//
// The layout is worked out when the page is drawn and again when its size
// changes, not when it scrolls: a note is fixed to the document, so scrolling
// moves it with the words it is about and nothing has to be asked of it.

// How far a note may be pushed from its passage before it stands after its
// paragraph instead, and how far before a short rule says it was pushed. A note
// after its paragraph moves the text below it, so which ones do is settled when
// the page is drawn or its width changes, and never while it is being read.
const MAX_DISPLACE = 160;
const TICK_AFTER = 24;
const GAP = 8;
const OBSTACLE_PAD = 4;
const LINE = 24;

const NOTES = '.y-mnote, .y-mfield';
const SET = '[data-lifted]';

export function initMarksLayout(prose) {
  const root = document.documentElement;
  // The layer holds nothing. It is where the margin is: the page's own stylesheet
  // shows it only where there is room, and the notes are set to its box.
  const layer = document.createElement('div');
  layer.className = 'y-mlayer';
  layer.dataset.markSkip = '';
  prose.append(layer);
  let composing = false;
  let queued = 0;
  // Whether the next layout settles which notes stand in the text.
  let settling = true;
  // How far below its words each mark's note or field was last set, by id.
  const pushed = new Map();

  // A note that has the keyboard shows all its words and its actions, and a field
  // grows as it is written in, so what stands below is moved again; one that
  // loses the keyboard is short again.
  prose.addEventListener('focusin', () => schedule());
  prose.addEventListener('focusout', () => schedule());
  prose.addEventListener('compositionstart', () => { composing = true; });
  prose.addEventListener('compositionend', () => {
    composing = false;
    schedule();
  });
  const grown = new ResizeObserver(() => schedule());

  // The page's own stylesheet says whether there is room.
  const capable = () => getComputedStyle(layer).display !== 'none';

  function lift(item) {
    item.dataset.lifted = '';
    grown.observe(item);
  }

  function drop(item) {
    grown.unobserve(item);
    delete item.dataset.lifted;
    delete item.dataset.displaced;
    for (const property of ['top', 'left', 'width', '--shift']) item.style.removeProperty(property);
  }

  // targetOf is where the words an item is about are, measured down from the top
  // of the text.
  function targetOf(item, top) {
    const id = item.dataset.mnote ?? item.dataset.mfield;
    if (id) {
      const piece = prose.querySelector(`mark[data-mark="${CSS.escape(id)}"]`);
      const rect = piece?.getClientRects()[0];
      if (rect && rect.height > 0) return rect.top - top;
    }
    // A mark of a whole section stands at its heading, and one of words that are
    // no longer there at what comes before it in the text.
    const heading = item.closest('.y-sect');
    if (heading) return heading.getBoundingClientRect().top - top;
    let before = item.previousElementSibling;
    while (before?.matches(NOTES)) before = before.previousElementSibling;
    if (!before) return 0;
    const rect = before.getBoundingClientRect();
    return (before.matches('.y-slotcard') ? rect.top : rect.bottom) - top;
  }

  // obstaclesIn are the controls that stand in the margin column already.
  function obstacles(top) {
    return [...prose.querySelectorAll('.y-margin')]
      .map((margin) => margin.getBoundingClientRect())
      .filter((rect) => rect.height > 0)
      .map((rect) => ({ top: rect.top - top - OBSTACLE_PAD, bottom: rect.bottom - top + OBSTACLE_PAD }))
      .sort((a, b) => a.top - b.top);
  }

  // heldOf is the item the reader is at: the field, or the note with the keyboard.
  const heldOf = (items) => items.find((item) => item.matches('.y-mfield')) ?? items.find((item) => item.contains(document.activeElement));
  const idOf = (item) => item.dataset.mfield ?? item.dataset.mnote ?? '';

  // heldTop is where the item the reader is at stands: where it was, or else at
  // its words, under the controls that stand beside them.
  function heldTop(item, target, blocks) {
    if (pushed.has(idOf(item))) return target + pushed.get(idOf(item));
    return blocks.reduce((y, block) => (y < block.bottom && y + LINE > block.top ? block.bottom : y), target);
  }

  // setBox puts an item at a height of the text and in the column of the margin.
  // The box it is measured from is the nearest one the item is positioned in,
  // which is the text itself unless something between has a position of its own.
  function setBox(item, y, top, column) {
    const from = item.offsetParent ?? prose;
    const box = from.getBoundingClientRect();
    item.style.top = `${Math.round(y + top - box.top - from.clientTop)}px`;
    item.style.left = `${Math.round(column.left - box.left - from.clientLeft)}px`;
    item.style.width = `${Math.round(column.width)}px`;
  }

  function solve() {
    const top = prose.getBoundingClientRect().top;
    const column = layer.getBoundingClientRect();
    const items = [...prose.querySelectorAll(SET)].filter((item) => !item.hidden);
    const wants = new Map(items.map((item, index) => [item, { target: targetOf(item, top), index }]));
    items.sort((a, b) => wants.get(a).target - wants.get(b).target || wants.get(a).index - wants.get(b).index);
    const blocks = obstacles(top);
    const place = (item, y) => {
      const push = Math.round(y - wants.get(item).target);
      setBox(item, y, top, column);
      pushed.set(idOf(item), push);
      item.toggleAttribute('data-displaced', push > TICK_AFTER);
      item.style.setProperty('--shift', `${push}px`);
    };
    const held = heldOf(items);
    if (held) {
      const y = heldTop(held, wants.get(held).target, blocks);
      place(held, y);
      blocks.push({ top: y, bottom: y + held.offsetHeight + GAP });
    }
    let cursor = 0;
    const docked = [];
    for (const item of items) {
      if (item === held) continue;
      const { target } = wants.get(item);
      const height = item.offsetHeight;
      let y = Math.max(target, cursor);
      for (let moved = true; moved;) {
        moved = false;
        for (const block of blocks) {
          if (y < block.bottom && y + height > block.top) {
            y = block.bottom;
            moved = true;
          }
        }
      }
      if (settling && y - target > MAX_DISPLACE) {
        docked.push(item);
        continue;
      }
      place(item, y);
      cursor = y + height + GAP;
    }
    return docked;
  }

  function layout() {
    queued = 0;
    if (composing) return;
    if (!capable()) {
      for (const item of prose.querySelectorAll(SET)) drop(item);
      root.dataset.marksLifted = '';
      return;
    }
    for (const item of prose.querySelectorAll(NOTES)) {
      if (!item.hasAttribute('data-lifted') && !item.hasAttribute('data-docked')) lift(item);
    }
    // Putting a note that has been pushed too far back into the text moves the
    // text, so the notes are laid out again against the words where they now are.
    for (let pass = 0; pass < 3; pass++) {
      const docked = solve();
      if (docked.length === 0) break;
      for (const item of docked) {
        drop(item);
        item.dataset.docked = '';
      }
    }
    settling = false;
    root.dataset.marksLifted = '';
  }

  function schedule() {
    if (queued) return;
    queued = requestAnimationFrame(layout);
  }

  // relayout sets the notes again. settle settles anew which of them stand in the
  // text: the width changed, or the text itself did.
  function relayout({ settle = false } = {}) {
    if (settle) {
      settling = true;
      pushed.clear();
      for (const item of prose.querySelectorAll('.y-mnote[data-docked]')) item.removeAttribute('data-docked');
    }
    schedule();
  }

  // hold makes a change of the page and leaves an element where it stands in the
  // window, by scrolling as far as the change moved it. Near the top of a page
  // there is not that far to scroll, and what is missing is kept empty after
  // where the change takes gone out, and after the notes there.
  function hold(element, change, gone = null) {
    const before = element?.getBoundingClientRect().top;
    const place = { parent: gone?.parentNode, next: gone?.nextSibling };
    while (place.next?.matches?.('.y-mnote')) place.next = place.next.nextSibling;
    change();
    if (queued) {
      cancelAnimationFrame(queued);
      layout();
    }
    if (!element?.isConnected) return;
    const moved = () => element.getBoundingClientRect().top - before;
    if (Math.abs(moved()) >= 1) scrollBy({ top: moved(), behavior: 'instant' });
    if (!gone || moved() > -1) return;
    const room = document.createElement('div');
    room.className = 'y-mroom';
    room.dataset.markSkip = '';
    place.parent.insertBefore(room, place.next);
    // The room parts margins that had met, so it is measured once it is there.
    let height = 0;
    for (let pass = 0; pass < 2; pass++) {
      height -= moved();
      room.style.height = `${height}px`;
    }
  }

  // Room that was kept is given back once the reader has scrolled past it.
  addEventListener('scrollend', () => {
    for (const room of prose.querySelectorAll('.y-mroom')) {
      if (room.getBoundingClientRect().bottom > 0) continue;
      const end = prose.getBoundingClientRect().bottom;
      room.remove();
      scrollBy({ top: prose.getBoundingClientRect().bottom - end, behavior: 'instant' });
    }
  });

  // unplace lets the note or field of a mark stand at its words again.
  const unplace = (id) => pushed.delete(id);

  let width = `${innerWidth} ${prose.getBoundingClientRect().width}`;
  const resized = () => {
    const now = `${innerWidth} ${prose.getBoundingClientRect().width}`;
    relayout({ settle: now !== width });
    width = now;
  };
  new ResizeObserver(resized).observe(prose);
  addEventListener('resize', resized);
  // A sheet of paper has no margin, so what stands there is printed in the text.
  addEventListener('beforeprint', () => {
    for (const item of prose.querySelectorAll(SET)) drop(item);
  });
  addEventListener('afterprint', schedule);
  document.fonts?.ready.then(() => relayout({ settle: true }));
  layout();

  // swap puts a note where an older one of the same mark stood, in the margin or
  // in the text, so what replaces it needs no laying out again from nothing.
  function swap(old, next) {
    for (const name of ['data-lifted', 'data-docked', 'data-displaced']) {
      if (old.hasAttribute(name)) next.setAttribute(name, '');
    }
    next.style.cssText = old.style.cssText;
    grown.unobserve(old);
    if (next.hasAttribute('data-lifted')) grown.observe(next);
    old.replaceWith(next);
    schedule();
  }

  return { relayout, swap, hold, unplace };
}

// The mark and its note light each other: pointing at or focusing either marks
// both, and the rest of the marks step back. Nothing here moves anything.
export function initIllumination(prose) {
  const idOf = (element) => element.dataset.mark ?? element.dataset.mnote;
  const lit = new Set();
  function light(id) {
    for (const element of prose.querySelectorAll(`[data-mark="${CSS.escape(id)}"], [data-mnote="${CSS.escape(id)}"]`)) {
      element.classList.add('is-lit');
      lit.add(element);
    }
    prose.classList.add('has-lit');
  }
  function dim() {
    for (const element of lit) element.classList.remove('is-lit');
    lit.clear();
    prose.classList.remove('has-lit');
  }
  const target = (event) => event.target.closest?.('mark[data-mark], .y-mnote[data-mnote]');
  prose.addEventListener('pointerover', (event) => {
    const element = target(event);
    if (!element) return;
    dim();
    light(idOf(element));
  });
  prose.addEventListener('pointerout', (event) => {
    const from = target(event);
    if (!from) return;
    const to = event.relatedTarget instanceof Element ? target({ target: event.relatedTarget }) : null;
    if (!to || idOf(to) !== idOf(from)) dim();
  });
  prose.addEventListener('focusin', (event) => {
    const element = target(event);
    if (!element) return;
    dim();
    light(idOf(element));
  });
  prose.addEventListener('focusout', (event) => {
    if (target(event)) dim();
  });
}
