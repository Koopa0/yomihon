// The reader's own marks on a note: a passage highlighted, a thought written
// beside it, a question.
//
// A mark is one thing in one of three states, and the page changes its state, its
// words and whether it is resolved by sending the change to the server and
// drawing what the server answers. The server also draws every mark when the page
// arrives, so the page that has just made a mark and the page that arrives with
// it are the same page; this file makes nothing the server did not draw first,
// except the words of a passage it was just handed.
//
// Nothing here keeps a mark in the browser: no storage, no copy to reconcile. A
// change is a request, and the answer is what the page shows. Another tab may
// have changed the mark since: what this page asks for is then made over that,
// unless it would take away words the reader has not been shown.

import { capture, covered, readWords, slotFor, spanIn, spanOf, unwrap, within, wrap } from './marks-text.js';
import { initIllumination, initMarksLayout } from './marks-layer.js';
import { copyFrom, plain, reasonOf, refused, send } from './marks-send.js';
import { createStatus } from './marks-status.js';
import { back, pageNow, whenShownAgain } from './shown.js';

// What holds the words of a mark, where the keyboard goes when it leaves one.
const CARRIER = 'p, li, pre, blockquote, td, th, h1, h2, h3, h4, h5, h6, div';
// The most steps a tab can take back, and how long a reader may stop typing
// before what they wrote is sent.
const UNDO_STEPS = 40;
const TYPING_PAUSE = 300;
// A mark is a line in a file with a bound on its size, and a page that is about
// to send more than that says so rather than guess at the reason.
const TOO_LONG = 32 * 1024;

const fmt = (text, value) => text.replace('%s', () => value);
const newId = () => [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, '0')).join('');

export function initMarks() {
  const article = document.querySelector('.y-article');
  const prose = article?.querySelector(':scope > .y-prose');
  if (!prose || document.querySelectorAll('.y-article').length !== 1) return null;
  const root = document.documentElement;
  const keeps = Boolean(article.dataset.marksEndpoint);
  const drawn = prose.querySelector('mark[data-mark], .y-mnote');
  if (!keeps && !drawn) return null;

  const layout = initMarksLayout(prose);
  initIllumination(prose);
  const marks = { key: (event) => navigationKey(event), escape: () => false, undo: () => false };
  const strings = JSON.parse(article.dataset.marksStrings ?? '{}');
  let status = null;

  // --- showing and hiding -------------------------------------------------

  const hidden = () => root.dataset.marks === 'hide';
  // A mark that is not drawn is not somewhere the keyboard can be left.
  function syncFocusable() {
    for (const piece of prose.querySelectorAll('mark.y-mark[tabindex]')) piece.tabIndex = hidden() ? -1 : 0;
  }
  function setShown(shown) {
    root.dataset.marks = shown ? 'show' : 'hide';
    if (shown && status?.says(strings.hiddenShow)) status.clear();
    syncFocusable();
    document.cookie = `yomihon_marks=${shown ? 'show' : 'hide'};path=/;max-age=31536000;samesite=lax`;
    layout.relayout({ settle: true });
  }

  const foldOver = (element) => element.parentElement.closest('details:not([open])');

  // The marks in the order they stand in the text. One in a closed fold has no
  // place of its own, and stands where the outermost of its folds does.
  function stops() {
    const found = [...prose.querySelectorAll('mark.y-mark[tabindex], .y-mnote[data-section], .y-mnote[data-changed]')];
    const top = (element) => {
      let drawn = element;
      for (let fold = foldOver(element); fold; fold = foldOver(fold)) drawn = fold;
      return drawn.getBoundingClientRect().top + scrollY;
    };
    return found.map((element, index) => ({ element, y: top(element), index })).sort((a, b) => a.y - b.y || a.index - b.index).map((s) => s.element);
  }

  function navigationKey(event) {
    if (event.key === 'm') {
      setShown(hidden());
      return true;
    }
    if (event.key !== '{' && event.key !== '}') return false;
    if (hidden()) {
      status?.say(strings.hiddenShow, { action: { label: strings.show, run: () => setShown(true) } });
      return true;
    }
    const all = stops();
    if (all.length === 0) return true;
    const at = all.indexOf(document.activeElement.closest?.('mark.y-mark, .y-mnote') ?? null);
    const next = event.key === '}' ? all[(at + 1) % all.length] : all[(at - 1 + all.length) % all.length];
    for (let fold = foldOver(next); fold; fold = foldOver(fold)) fold.open = true;
    next.scrollIntoView({ block: 'center' });
    next.focus({ preventScroll: true });
    return true;
  }

  // The list of marks leads to one of them, which has to be drawn to be led to.
  // It is for this visit: what the reader chose for every page stays as it was.
  const asked = location.hash.length > 1 && document.getElementById(location.hash.slice(1));
  if (hidden() && asked && asked.matches('mark.y-mark, .y-mnote')) {
    root.dataset.marks = 'show';
    layout.relayout({ settle: true });
    asked.scrollIntoView({ block: 'center' });
  }
  syncFocusable();
  if (!keeps) return marks;

  // --- the page's own parts ------------------------------------------------

  const endpoint = article.dataset.marksEndpoint;
  const path = article.dataset.marksPath;
  // Where a passage is asked for as text with its source, absent for a note the
  // rules keep from being handed out: nothing on the page then offers a copy.
  const cite = article.dataset.marksCite;
  const toolbar = article.querySelector('[data-marks-toolbar]');
  status = createStatus(article.querySelector('[data-marks-status]'));

  // --- what is known of each mark ------------------------------------------

  const known = new Map(); // id -> the mark as the server last answered it
  const bases = new Map(); // id -> what the page has read of it
  const spans = new Map(); // id -> where its words are, for a mark that is not drawn
  const queues = new Map(); // id -> the request in flight, so changes go one at a time
  const newest = new Map(); // edit id -> the newest send number made of that edit

  const piecesOf = (id) => [...prose.querySelectorAll(`mark[data-mark="${CSS.escape(id)}"]`)];
  const noteOf = (id) => document.getElementById(`mn-${id}`);

  // undraw takes a mark off its words and keeps where they are, so that it can be
  // drawn there again.
  function undraw(id) {
    const pieces = piecesOf(id);
    if (pieces.length === 0) return;
    const span = spanOf(readWords(prose), pieces);
    if (span) spans.set(id, span);
    unwrap(pieces);
  }

  // look is what the reader sees of a mark in a text: its state and the words
  // with it, which the note of a whole section carries as an attribute.
  function lookIn(text, id) {
    const drawn = text.querySelector(`[id="mn-${id}"]`) ?? text.querySelector(`mark[data-mark="${id}"]`);
    if (!drawn) return null;
    const words = drawn.querySelector('.y-mnote__words:not(.y-mnote__words--quote)');
    return { state: drawn.dataset.state, words: plain(words?.textContent || words?.dataset.text) };
  }
  const lookOf = (id) => lookIn(prose, id);

  // read asks for a mark as it is now, and shows it where that is not what the
  // page shows. The answer is null where there is no such mark.
  async function read(id, { keepalive = false } = {}) {
    const { status: got, json } = await send('GET', `${endpoint}/${id}`, null, { keepalive });
    if (got === 200) show(json);
    else if (got === 404) show({ id, path, deleted: true });
    return got === 200 ? json : null;
  }

  function show(mark) {
    const look = lookOf(mark.id);
    if (mark.deleted ? look : look?.state !== stateOf(mark) || look.words !== plain(mark.body)) draw(mark);
    else remember(mark);
  }

  // wanted is a mark as a control that was pressed needs it. One that is not to be
  // had is said, since the press then does nothing.
  async function wanted(id, { failure = strings.notChanged, now = false } = {}) {
    let why = { gone: true };
    try {
      const mark = (now ? null : known.get(id)) ?? (await read(id));
      if (mark && !mark.deleted) return mark;
    } catch {
      why = { status: 0 };
    }
    status.say(fmt(failure, reason(why)), { failed: true });
    return null;
  }

  function remember(mark) {
    mark.body ??= '';
    mark.quote ??= '';
    mark.anchor ??= '';
    known.set(mark.id, mark);
    bases.set(mark.id, mark.seen);
  }

  // change is one change to one mark, made on top of what the page last read of
  // it. A page that is told it has not read the newest reads it, shows it, and
  // makes the change over that. A change that takes words away takes only words
  // the reader has seen, which mine holds or else the page shows: over any other
  // it is not made, and unread is the answer. A step that is taken back is made
  // on the mark it left and on nothing newer, which is exact. The answer says
  // what the mark was before the change.
  function change(method, id, patch, { mine = null, exact = false, keepalive = false, immediate = false } = {}) {
    // The newest send of each editing session: an older one that is told it is
    // stale was held up, and what it carried is in the newer.
    if (patch.edit) newest.set(patch.edit.id, Math.max(newest.get(patch.edit.id) ?? 0, patch.edit.seq));
    const older = () => patch.edit && patch.edit.seq < newest.get(patch.edit.id);
    const takes = method === 'DELETE' || patch.body !== undefined;
    const run = async () => {
      const shown = mine ?? new Set([lookOf(id)?.words]);
      const unread = (mark) => takes && !exact && !mark.deleted && mark.body !== '' && !shown.has(plain(mark.body));
      if (!bases.has(id)) {
        const now = await read(id, { keepalive });
        if (!now) return { ok: false, gone: true };
        if (unread(now)) return { ok: false, unread: true };
      }
      for (let attempt = 0; attempt < 2; attempt++) {
        const was = asOf(id);
        // Words written here go into a mark another tab has made a question of,
        // and leave it one.
        const kind = mine && known.get(id)?.kind === 'question' ? undefined : patch.kind;
        const answer = await send(method, `${endpoint}/${id}`, { seen: bases.get(id), ...patch, kind }, { keepalive });
        if (answer.status === 200) {
          draw(answer.json);
          return { ok: true, was };
        }
        const why = answer.status === 409 ? answer.json?.reason : '';
        if (why === 'superseded' || (why === 'stale' && older())) return { ok: true, silent: true };
        if (why === 'stale') {
          const now = await read(id, { keepalive });
          if (exact) return { ok: false, stale: true };
          if (now && unread(now)) return { ok: false, unread: true };
          if (now && attempt === 0) continue;
        }
        if (why === 'gone') {
          known.delete(id);
          bases.delete(id);
          await read(id, { keepalive });
          return { ok: false, gone: true };
        }
        return refused(answer);
      }
      return { ok: false, status: 409 };
    };
    // A send made as the page is leaving does not wait behind another: the
    // server judges which of the two is newer by their edit numbers.
    const before = queues.get(id) ?? Promise.resolve();
    const queued = immediate ? run() : before.then(run, run);
    queues.set(id, Promise.allSettled([before, queued]));
    return queued.catch(() => ({ ok: false, status: 0 }));
  }

  // --- drawing what the server answered ------------------------------------

  const isResolved = (mark) => Boolean(mark.kind === 'question' && mark.resolved && !mark.resolved.startsWith('0001'));
  const stateOf = (mark) => (isResolved(mark) ? 'resolved' : mark.kind);

  function fragmentOf(html) {
    const template = document.createElement('template');
    template.innerHTML = html;
    return template.content.firstElementChild;
  }

  function sectionSlot(anchor) {
    const heading = anchor ? prose.querySelector(`[id="${CSS.escape(anchor)}"]`) : null;
    const sect = heading?.closest('.y-sect, .y-slotcard') ?? heading;
    if (!sect) return { parent: prose, before: prose.querySelector(':scope > .y-mlayer') };
    // The box of a heading holds what is about its section, so that nothing comes
    // between it and the text under it.
    if (sect.matches('.y-sect')) return { parent: sect, before: null };
    let at = sect;
    while (at.nextElementSibling?.matches('.y-mnote[data-section], .y-mfield[data-section]')) at = at.nextElementSibling;
    return { parent: at.parentNode, before: at.nextSibling };
  }

  function slotOf(mark) {
    const pieces = piecesOf(mark.id);
    if (pieces.length > 0) return slotFor(prose, pieces[pieces.length - 1]);
    return sectionSlot(mark.anchor);
  }

  // draw is a mark as the server answered it: its words in the text, its note in
  // the margin, or neither where it is deleted. One of another note's, made from
  // a concept opened over this one, is only remembered.
  function draw(mark) {
    remember(mark);
    if (mark.path !== path) return;
    const had = noteOf(mark.id);
    if (mark.deleted) {
      undraw(mark.id);
      had?.remove();
      reflectPlaces();
      layout.relayout();
      return;
    }
    if (mark.quote && piecesOf(mark.id).length === 0 && spans.has(mark.id)) {
      const { start, end } = spans.get(mark.id);
      wrap(prose, start, end, { class: 'y-mark', 'data-mark': mark.id }, { tabindex: '0' });
    }
    const pieces = piecesOf(mark.id);
    for (const piece of pieces) {
      piece.dataset.kind = mark.kind;
      piece.dataset.state = stateOf(mark);
    }
    let note = null;
    if (mark.note) {
      note = fragmentOf(mark.note);
      // While its words are being written the field stands in the note's place.
      if (field?.id === mark.id) {
        field.note = note;
        note.hidden = true;
      }
      const keyboard = had?.contains(document.activeElement);
      if (had) {
        layout.swap(had, note);
      } else {
        const slot = slotOf(mark);
        slot.parent.insertBefore(note, slot.before);
      }
      addActions(note);
      if (keyboard) note.focus({ preventScroll: true });
    } else {
      had?.remove();
    }
    const first = pieces[0];
    if (first) {
      first.setAttribute('tabindex', '0');
      first.setAttribute('aria-label', note?.getAttribute('aria-label') ?? fmt(strings.nameHighlight, opening(mark.quote)));
      for (const rest of pieces.slice(1)) {
        rest.removeAttribute('tabindex');
        rest.removeAttribute('aria-label');
      }
    }
    reflectPlaces();
    layout.relayout();
  }

  function opening(text) {
    const squeezed = text.replace(/\s+/g, ' ').trim();
    const runes = [...squeezed];
    return runes.length <= 20 ? squeezed : `${runes.slice(0, 20).join('').trim()}…`;
  }

  // --- what a mark can be asked to do ------------------------------------

  function button(label, run, extra = {}) {
    const element = document.createElement('button');
    element.type = 'button';
    element.className = 'y-mnote__act';
    element.textContent = label;
    for (const [name, value] of Object.entries(extra)) element.dataset[name] = value;
    element.addEventListener('click', run);
    return element;
  }

  // A server-rendered note has its words before the first request for the mark.
  function addActions(note) {
    const id = note.dataset.mnote;
    note.querySelector('.y-mnote__acts')?.remove();
    const acts = document.createElement('div');
    acts.className = 'y-mnote__acts';
    acts.lang = document.documentElement.lang;
    const kind = note.dataset.kind;
    const resolved = note.dataset.state === 'resolved';
    const hasWords = note.querySelector('.y-mnote__words:not(.y-mnote__words--quote)') !== null;
    const emptyQuestion = note.dataset.state === 'question' && !hasWords;
    acts.append(button(emptyQuestion ? strings.words : strings.edit, () => openField(id), { act: 'edit' }));
    if (kind === 'question') {
      acts.append(button(resolved ? strings.reopen : strings.resolve, () => resolve(id, !resolved), { act: 'resolve' }));
    } else {
      acts.append(button(strings.ask, () => turn(id, 'question'), { act: 'ask' }));
    }
    const more = document.createElement('details');
    more.className = 'y-mnote__more';
    const summary = document.createElement('summary');
    summary.textContent = strings.more;
    more.append(summary);
    const list = document.createElement('div');
    list.className = 'y-mnote__morelist';
    if (kind === 'question') {
      if (hasWords) list.append(button(strings.toThought, () => turn(id, 'thought'), { act: 'thought' }));
      else if (piecesOf(id).length > 0) list.append(button(strings.toHighlight, () => turn(id, 'highlight'), { act: 'highlight' }));
    }
    if (cite) list.append(button(strings.copy, () => copyMark(id), { act: 'copy' }));
    list.append(button(strings.delete, () => remove(id), { act: 'delete' }));
    more.append(list);
    acts.append(more);
    note.append(acts);
  }

  for (const note of prose.querySelectorAll('.y-mnote[data-mnote]')) addActions(note);

  // --- a page that is shown again ------------------------------------------

  // refresh draws what has become of the marks since this page was written. The
  // one being written in is left alone: what the field sends says whether it has
  // changed.
  async function refresh(arriving) {
    const now = await pageNow();
    const page = now?.querySelector('.y-article > .y-prose');
    if (!page) return;
    const theirs = readWords(page);
    const ours = readWords(prose);
    const idsIn = (text) => [...text.querySelectorAll('mark.y-mark[tabindex], .y-mnote')].map(({ dataset }) => dataset.mark ?? dataset.mnote);
    const differs = (id) => {
      const [here, there] = [lookIn(prose, id), lookIn(page, id)];
      return here?.state !== there?.state || here?.words !== there?.words;
    };
    const changed = [...new Set([...idsIn(prose), ...idsIn(page)])].filter((id) => id !== field?.id && differs(id));
    const read = await Promise.all(changed.map(async (id) => {
      const base = bases.get(id);
      const { status: got, json } = await send('GET', `${endpoint}/${id}`);
      return got === 200 ? { base, mark: json } : null;
    })).catch(() => []);
    // One that was changed here in the meantime is drawn already.
    const fresh = read.filter((one) => one && bases.get(one.mark.id) === one.base && one.mark.id !== field?.id);
    if (fresh.length === 0) return;
    // The browser put a reader who came back where they were in the page that had
    // these marks, which this was not until now. Otherwise what is being written,
    // chosen or read stays put.
    const left = arriving ? placeLeft() : null;
    const reading = field?.parts.element ?? (captured && elementAt(getSelection().focusNode)) ?? [...prose.querySelectorAll('p, li, pre, td, h1, h2, h3, h4, h5, h6')].find((element) => element.getBoundingClientRect().bottom > innerHeight / 4);
    layout.hold(left === null ? reading : null, () => {
      for (const { mark } of fresh) {
        const pieces = [...page.querySelectorAll(`mark[data-mark="${mark.id}"]`)];
        const span = pieces.length > 0 && spanOf(theirs, pieces);
        const here = span && spanIn(ours, theirs, span);
        if (here) spans.set(mark.id, here);
        show(mark);
      }
    });
    if (left !== null) scrollTo({ top: Number(left), behavior: 'instant' });
  }
  const elementAt = (node) => (node?.nodeType === Node.TEXT_NODE ? node.parentElement : node);
  // placeLeft is how far down the page was when the reader last left it, null
  // where the browser keeps nothing.
  const leftAt = `yomihon.left ${location.pathname}`;
  function placeLeft() {
    try {
      return sessionStorage.getItem(leftAt);
    } catch {
      return null;
    }
  }
  addEventListener('pagehide', () => {
    try {
      sessionStorage.setItem(leftAt, scrollY);
    } catch {
      // Then there is none to go back to.
    }
  });
  let coming = back;
  whenShownAgain(() => {
    refresh(coming);
    coming = false;
  });
  // A page loaded again was asked for before the words being written in it were
  // sent.
  if (performance.getEntriesByType('navigation')[0]?.type === 'reload') refresh(false);

  // --- the line at the bottom and what can be taken back -------------------

  // A step is one mark as it was before a change and as the change left it, each
  // with the seen the server gave that value. Taking it back puts the first there
  // and doing it again the second, and either is done only on the very value the
  // other end is: a later change of the same mark, here or in another tab, is not
  // written over, also where it left the mark looking the same.
  const undoable = [];
  const NOTHING = { deleted: true };
  const asOf = (id) => {
    const mark = known.get(id);
    if (!mark || mark.deleted) return { ...NOTHING, seen: mark?.seen };
    return { kind: mark.kind, body: mark.body, resolved: isResolved(mark), seen: mark.seen };
  };
  // A mark that is given back an earlier value is a new value to the server, and
  // the steps that led to or from the earlier one go on from the new.
  const became = new Map(); // the seen of a value -> the seen of the same, given back
  const seenNow = (state) => {
    let seen = state.seen;
    while (became.has(seen)) seen = became.get(seen);
    return seen;
  };
  function givenBack(id, state) {
    const was = seenNow(state);
    const now = bases.get(id);
    if (!was) state.seen = now;
    else if (was !== now) became.set(was, now);
  }
  const same = (a, b) => Boolean(a.deleted) === Boolean(b.deleted) && a.kind === b.kind && a.body === b.body && a.resolved === b.resolved;

  // record keeps a change that was just made. what names it once it is taken
  // back, said is what the line says when it is made.
  function record({ id, what, said, before }) {
    const entry = { id, what, said, before: { ...before }, after: asOf(id) };
    undoable.unshift(entry);
    undoable.length = Math.min(undoable.length, UNDO_STEPS);
    return entry;
  }

  // did records a change and says it, with the way back: the line on screen is
  // always about the last thing done.
  function did(step) {
    sayWithUndo(record(step));
  }

  const sayWithUndo = (entry) => sayUndo(entry.said, entry);

  // sayUndo and sayRedo say something of a step beside the way back from it and
  // the way to it again. A step that could not be taken is still offered.
  const sayUndo = (text, entry, how) => status.say(text, { ...how, action: { label: strings.undo, run: () => inTurn(() => takeBack(entry)) } });
  const sayRedo = (text, entry, how) => status.say(text, { ...how, action: { label: strings.redo, run: () => inTurn(() => doAgain(entry)) } });

  const reason = (result, size = 0) => {
    if (result.unread) return strings.reasonChanged;
    if (result.gone) return strings.reasonGone;
    return size > TOO_LONG ? strings.reasonTooLong : reasonOf(strings, result);
  };

  // One step is taken back or done again at a time, each on what the one before
  // it left.
  let stepping = Promise.resolve();
  const inTurn = (run) => {
    stepping = stepping.then(run, run);
    return stepping;
  };

  // restore makes a mark what it was, its words with it.
  async function restore(id, to, base = null) {
    if (to.deleted) return change('DELETE', id, base ?? {}, { exact: true });
    if (!base && asOf(id).deleted) {
      const back = await change('PUT', id, {}, { exact: true });
      if (!back.ok || same(asOf(id), to)) return back;
    }
    const patch = { ...base, kind: to.kind, body: to.body };
    if (to.kind === 'question') patch.resolved = to.resolved;
    return change('PATCH', id, patch, { exact: true });
  }

  // step moves a mark from one end of a change to the other, and leaves the
  // keyboard on it, or where it stood when it is there no more.
  async function step(id, from, to) {
    try {
      if (!known.has(id)) await read(id);
    } catch {
      return { ok: false, status: 0 };
    }
    if (seenNow(from) !== bases.get(id)) return { ok: false, stale: true };
    const place = placeOf(id);
    const result = await restore(id, to);
    if (result.ok) {
      givenBack(id, to);
      focusFrom(place);
    }
    return result;
  }

  async function takeBack(entry) {
    const result = await step(entry.id, entry.after, entry.before);
    const cannot = result.gone || result.stale;
    if (result.ok || cannot) {
      const at = undoable.indexOf(entry);
      if (at >= 0) undoable.splice(at, 1);
    }
    if (result.ok) {
      sayRedo(fmt(strings.undone, entry.what), entry);
      return;
    }
    if (cannot) status.say(strings.cannotUndo);
    else sayUndo(fmt(strings.notUndone, reason(result)), entry, { failed: true });
  }

  async function doAgain(entry) {
    const result = await step(entry.id, entry.before, entry.after);
    if (result.ok) {
      undoable.unshift(entry);
      sayWithUndo(entry);
      return;
    }
    if (result.gone || result.stale) status.say(strings.cannotRedo);
    else sayRedo(fmt(strings.notChanged, reason(result)), entry, { failed: true });
  }

  async function undoLast() {
    // What an open field holds is the last thing done.
    if (field) await finish(field);
    if (field) return;
    const entry = undoable[0];
    if (!entry) {
      status.say(strings.nothingToUndo);
      return;
    }
    await takeBack(entry);
  }

  // --- making a mark -------------------------------------------------------

  async function keep(captured, kind, body = '') {
    const id = newId();
    const request = {
      id, kind, path, anchor: captured.anchor, quote: captured.quote,
      before: captured.before, after: captured.after, body,
    };
    let answer;
    try {
      answer = await send('POST', endpoint, request);
    } catch {
      // The answer never came, which does not say the mark was not kept. The id
      // is the page's own, so it is asked for, and sent again only if it is not
      // there; either way nothing is kept twice.
      try {
        answer = await send('GET', `${endpoint}/${id}`);
        if (answer.status !== 200) answer = await send('POST', endpoint, request);
      } catch {
        return { ok: false, status: 0 };
      }
    }
    if (answer.status !== 200 && answer.status !== 201) return refused(answer);
    if (hidden()) setShown(true);
    // A passage marked the same way already is answered with the mark it has.
    if (captured.quote) spans.set(answer.json.id, { start: captured.start, end: captured.end });
    draw(answer.json);
    return { ok: true, mark: answer.json };
  }

  // sameWords finds a mark that is on exactly the words that were chosen.
  function sameWords(captured) {
    const words = readWords(prose);
    for (const { dataset } of prose.querySelectorAll('mark.y-mark[tabindex]')) {
      const span = spanOf(words, piecesOf(dataset.mark));
      if (span?.start === captured.start && span.end === captured.end) return dataset.mark;
    }
    return null;
  }

  // clearSelection leaves the caret at the end of what was chosen, where a reader
  // on the keyboard goes on from, and answers the way to choose it again.
  function clearSelection() {
    const selection = getSelection();
    if (selection.rangeCount === 0) return () => {};
    const chosen = selection.getRangeAt(0).cloneRange();
    selection.collapseToEnd();
    hideToolbar();
    return () => {
      if (!getSelection().isCollapsed) return;
      getSelection().removeAllRanges();
      getSelection().addRange(chosen);
    };
  }

  async function highlight(captured) {
    const existing = sameWords(captured);
    if (existing) {
      clearSelection();
      openField(existing);
      return;
    }
    const again = clearSelection();
    const result = await keep(captured, 'highlight');
    if (!result.ok) {
      again();
      failedToKeep(result);
      return;
    }
    const id = result.mark.id;
    openField(id, { made: record({ id, what: strings.whatHighlight, said: strings.nowLit, before: NOTHING }) });
  }

  async function ask(captured) {
    const existing = sameWords(captured);
    if (existing) {
      clearSelection();
      focusMark(existing);
      await turn(existing, 'question');
      return;
    }
    const again = clearSelection();
    const result = await keep(captured, 'question');
    if (!result.ok) {
      again();
      failedToKeep(result);
      return;
    }
    did({ id: result.mark.id, what: strings.whatQuestion, said: strings.askedUndo, before: NOTHING });
  }

  function failedToKeep(result) {
    status.say(result.reason === 'place' ? strings.ambiguous : fmt(strings.markNotKept, reason(result)), { failed: true });
  }

  // --- a question about a whole place --------------------------------------

  // The button beside a heading or on a drill card is pressed while the place has
  // an open question, which is the note drawn there and nothing kept apart.
  const places = new Map(); // anchor -> its button
  let asking = false;
  const askedAt = (anchor) => [...prose.querySelectorAll('.y-mnote[data-section][data-state="question"]')].find((note) => note.dataset.anchor === anchor);
  function reflectPlaces() {
    for (const [anchor, control] of places) control.setAttribute('aria-pressed', String(Boolean(askedAt(anchor))));
  }

  async function askAbout(anchor) {
    if (field) await finish(field, { left: true });
    if (field) return;
    const there = askedAt(anchor);
    if (!there) {
      const result = await keep({ anchor, quote: '', before: '', after: '' }, 'question');
      if (!result.ok) failedToKeep(result);
      else did({ id: result.mark.id, what: strings.whatQuestion, said: strings.askedUndo, before: NOTHING });
      return;
    }
    // The question is asked for as it is now: words may have been written in it
    // on another page, and a press that marks a place takes none away.
    const id = there.dataset.mnote;
    const mark = await wanted(id, { failure: strings.notDeleted, now: true });
    if (!mark || stateOf(mark) !== 'question') return;
    if (mark.body !== '') {
      focusMark(id);
      status.say(strings.askedWithWords);
      return;
    }
    await remove(id, { exact: true });
  }

  marks.place = (anchor, control) => {
    places.set(anchor, control);
    control.disabled = false;
    control.addEventListener('click', () => {
      if (asking) return;
      asking = true;
      askAbout(anchor).finally(() => {
        asking = false;
      });
    });
    reflectPlaces();
  };

  // noted takes in a change that was made of a mark in another note, so that it
  // is taken back as any other is. was is the mark before it, if there was one.
  marks.noted = (mark, was = null) => {
    if (was) remember(was);
    const before = asOf(was ? mark.id : null);
    remember(mark);
    if (mark.deleted) did({ id: mark.id, what: strings.whatDelete, said: strings.deleted, before });
    else did({ id: mark.id, what: strings.whatQuestion, said: strings.askedUndo, before });
  };

  // --- copying with the source --------------------------------------------

  const sayCopied = (copied) => status.say(copied ? strings.copied : strings.notCopied, { failed: !copied });

  async function copyMark(id) {
    sayCopied(await copyFrom(`${endpoint}/${id}/copy`));
  }

  // The selection stays, as it does when a browser copies one.
  async function copyPassage({ anchor, passage, code, language }) {
    sayCopied(await copyFrom(cite, { path, anchor, quote: passage, code, language }));
  }

  // --- changing one --------------------------------------------------------

  const TURNED = {
    question: [strings.whatQuestion, strings.askedUndo],
    thought: [strings.whatThought, strings.nowThought],
    highlight: [strings.whatToHighlight, strings.nowHighlight],
  };

  async function turn(id, kind) {
    const mark = await wanted(id);
    if (!mark) return;
    if (mark.kind === kind) {
      if (kind === 'question') status.say(strings.alreadyAsked);
      return;
    }
    const patch = { kind };
    // Another tab may have added words since the menu opened. Never clear
    // them to make a highlight, even if the change races the request.
    if (kind === 'highlight' && mark.body) {
      status.say(fmt(strings.notChanged, strings.reasonChanged), { failed: true });
      return;
    }
    if (kind === 'question') patch.resolved = false;
    const result = await change('PATCH', id, patch);
    if (!result.ok) {
      status.say(fmt(strings.notChanged, reason(result)), { failed: true });
      return;
    }
    const [what, said] = TURNED[kind];
    did({ id, what, said, before: result.was });
    focusMark(id);
  }

  async function resolve(id, resolved) {
    const mark = await wanted(id);
    if (!mark || mark.kind !== 'question') return;
    const result = await change('PATCH', id, { resolved });
    if (!result.ok) {
      status.say(fmt(strings.notChanged, reason(result)), { failed: true });
      return;
    }
    if (resolved) did({ id, what: strings.whatResolve, said: strings.nowResolved, before: result.was });
    else did({ id, what: strings.whatReopen, said: strings.askedUndo, before: result.was });
    focusMark(id);
  }

  // focusMark puts the keyboard on a mark: its note, which holds the actions, or
  // the words themselves where it has none. The page scrolls only when neither is
  // on the screen.
  function focusMark(id) {
    const note = noteOf(id)?.closest('[hidden]') ? null : noteOf(id);
    const piece = piecesOf(id)[0];
    const target = note ?? piece;
    target?.focus({ preventScroll: true });
    if (target && !onScreen(target) && !(piece && onScreen(piece))) target.scrollIntoView({ block: 'nearest' });
  }

  function onScreen(element) {
    const box = element.getBoundingClientRect();
    return box.height > 0 && box.top >= 0 && box.bottom <= innerHeight;
  }

  // --- taking one away -----------------------------------------------------

  // placeOf is where a mark stands before it is changed, so that the keyboard has
  // somewhere to go when it is there no more.
  function placeOf(id) {
    const piece = piecesOf(id)[0] ?? noteOf(id);
    const whole = noteOf(id)?.dataset.anchor;
    return { id, stood: Boolean(piece), order: stops(), button: whole === undefined ? null : places.get(whole), carrier: piece?.closest(CARRIER) };
  }

  // focusFrom leaves the keyboard on the mark. After a mark goes, it goes to the
  // next one, or the one before, or the paragraph it was in, and after one about
  // a whole place to the button of that place: never to the page.
  function focusFrom({ id, stood, order, button: control, carrier }) {
    if (piecesOf(id).length > 0 || noteOf(id)) {
      focusMark(id);
      return;
    }
    if (!stood) return;
    if (control?.checkVisibility()) {
      control.focus({ preventScroll: true });
      return;
    }
    const ours = (element) => (element.dataset.mark ?? element.dataset.mnote) === id;
    const index = order.findIndex(ours);
    const around = order.filter((element) => !ours(element) && element.isConnected);
    const after = order.slice(index + 1).find((element) => !ours(element) && element.isConnected);
    const next = after ?? around[around.length - 1];
    if (next) {
      next.focus({ preventScroll: true });
      return;
    }
    if (carrier?.isConnected) {
      carrier.setAttribute('tabindex', '-1');
      carrier.focus({ preventScroll: true });
    }
  }

  async function remove(id, options = {}) {
    const place = placeOf(id);
    const result = await change('DELETE', id, {}, options);
    if (!result.ok) {
      if (!result.gone) status.say(fmt(strings.notDeleted, reason(result)), { failed: true });
      return;
    }
    focusFrom(place);
    did({ id, what: strings.whatDelete, said: strings.deleted, before: result.was });
  }

  // --- the field the words are written in ----------------------------------

  let field = null;

  // press is what the pointer was last pressed on, and over, which is answered
  // once it is let go and what it did has been done.
  const press = { on: null, over: Promise.resolve() };
  document.addEventListener('pointerdown', (event) => {
    press.on = event.target;
    press.over = new Promise((resolve) => {
      const up = new AbortController();
      const letGo = (event) => {
        // The window's own blur, which a release elsewhere is known by.
        if (event.type === 'blur' && event.target !== window) return;
        up.abort();
        setTimeout(resolve);
      };
      for (const name of ['pointerup', 'pointercancel', 'blur']) addEventListener(name, letGo, { signal: up.signal, capture: true });
    });
  }, { capture: true });

  function buildField(section, name) {
    const element = document.createElement('div');
    element.className = 'y-mfield';
    element.lang = document.documentElement.lang;
    if (section) element.dataset.section = '';
    const label = document.createElement('p');
    label.className = 'y-mfield__label';
    label.textContent = name;
    const text = document.createElement('textarea');
    text.className = 'y-mfield__text';
    text.rows = 3;
    text.setAttribute('aria-label', name);
    text.spellcheck = false;
    const said = document.createElement('p');
    said.className = 'y-mfield__said';
    said.hidden = true;
    const bar = document.createElement('div');
    bar.className = 'y-mfield__bar';
    const done = document.createElement('button');
    done.type = 'button';
    done.className = 'y-mfield__done';
    done.append(strings.done, ' ');
    const kbd = document.createElement('kbd');
    kbd.className = 'ui-kbd';
    kbd.textContent = `${root.dataset.modifier}↵`;
    done.append(kbd);
    const cancel = document.createElement('button');
    cancel.type = 'button';
    cancel.className = 'y-mfield__cancel';
    cancel.textContent = strings.cancel;
    bar.append(done, cancel);
    element.append(label, text, said, bar);
    return { element, text, said, done, cancel };
  }

  // openings counts the times a field was asked for. A mark is read before its
  // field opens, and only the last one asked for does: one whose answer is late
  // does not take the keyboard from it.
  let openings = 0;
  async function openField(id, { anchor = '', from = null, made = null } = {}) {
    openings += 1;
    const asked = openings;
    if (field) {
      await finish(field, { left: true });
      if (field) return;
    }
    const mark = id ? await wanted(id) : null;
    if ((id && !mark) || asked !== openings) return;
    const section = id ? !mark.quote : true;
    const place = mark?.anchor ?? anchor;
    const heading = document.getElementById(place);
    let scope = strings.wholeNote;
    if (!section) scope = fmt(strings.passage, opening(mark.quote));
    else if (heading?.closest('.y-slotcard')) scope = strings.drill;
    else if (place) scope = [strings.wholeSection, opening(heading?.textContent || place)].join(' · ');
    let action = strings.writeThought;
    if (mark?.body) action = strings.editing;
    else if (mark?.kind === 'question') action = strings.words;
    else if (!section) action = strings.optional;
    const parts = buildField(section, [action, scope].join(' · '));
    const session = {
      id,
      from,
      // The highlight the field was opened with, which is all there is to say
      // where nothing is written.
      made,
      anchor: place,
      parts,
      edit: { id: newId(), seq: 0 },
      confirmed: 0,
      // A thought on a section is not made yet, and is made under this id each
      // time it is tried, so that a try whose answer was lost is not a second.
      draftId: id ? null : newId(),
      created: null,
      creating: null,
      making: null,
      // The mark as it was when the field opened, which cancelling goes back to
      // and the step that closing it leaves is made from.
      before: asOf(id),
      // The words the reader has had in this field, which it may write over.
      mine: new Set([plain(mark?.body)]),
      // Whether the reader has been shown words another page has written since.
      facing: false,
      timer: 0,
      beforeComposition: null,
      failed: false,
      note: id ? noteOf(id) : null,
    };
    if (id) parts.element.dataset.mfield = id;
    parts.text.value = mark?.body ?? '';
    // Above a closed question the field opens there in the text, where the reader
    // is, and the thought it keeps stands beside the heading of the section.
    const prompt = from?.closest('.y-predict');
    let slot;
    if (prompt) {
      slot = { parent: prompt.parentNode, before: prompt.nextSibling };
      parts.element.dataset.docked = '';
    } else {
      slot = id ? slotOf(mark) : sectionSlot(anchor);
      // A note that is written in from itself stays where it is, and one that is
      // written in from its words is brought to them.
      if (session.note?.hasAttribute('data-docked')) parts.element.dataset.docked = '';
      if (!session.note?.contains(document.activeElement)) layout.unplace(id ?? '');
    }
    if (session.note) session.note.hidden = true;
    field = session;
    wireField(session);
    // The field is set in its place before it takes the keyboard, so that the
    // browser has nothing to scroll to that is not where it will be.
    layout.hold(null, () => {
      slot.parent.insertBefore(parts.element, slot.before);
      // It stands in the room that was kept for the one before it here.
      if (parts.element.nextElementSibling?.matches('.y-mroom')) parts.element.nextElementSibling.remove();
      layout.relayout();
    });
    // The line is about what was done before this, and its way back would run
    // while the field is written in.
    status.clear();
    parts.text.focus({ preventScroll: true });
    parts.element.scrollIntoView({ block: 'nearest', behavior: 'instant' });
  }

  function wireField(session) {
    const { text, done, cancel, element } = session.parts;
    const settle = () => {
      clearTimeout(session.timer);
      session.timer = setTimeout(() => flush(session), TYPING_PAUSE);
    };
    text.addEventListener('input', () => {
      if (session.beforeComposition === null) settle();
    });
    text.addEventListener('compositionstart', () => {
      clearTimeout(session.timer);
      session.beforeComposition = text.value;
    });
    text.addEventListener('compositionend', () => {
      session.beforeComposition = null;
      settle();
    });
    text.addEventListener('blur', (event) => {
      // A blur save would hide Retry and move Cancel before the click arrives.
      if (element.contains(event.relatedTarget)) return;
      if (session.beforeComposition === null) flush(session, { keepalive: true });
    });
    text.addEventListener('keydown', (event) => {
      if (event.isComposing) return;
      if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') {
        event.preventDefault();
        if (event.repeat) return;
        close(session);
        return;
      }
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        close(session);
      }
    });
    text.addEventListener('keydown', (event) => {
      if (event.key === 'Enter' && (event.metaKey || event.ctrlKey) && event.isComposing) {
        status.say(strings.composing);
      }
    });
    done.addEventListener('click', () => close(session));
    cancel.addEventListener('click', () => abandon(session));
    // A press on the field's own ground leaves the keyboard in it.
    element.addEventListener('mousedown', (event) => {
      if (!event.target.closest('textarea, button')) event.preventDefault();
    });
    // Leaving the field for anywhere else closes it, as long as what was written
    // was kept.
    element.addEventListener('focusout', (event) => {
      if (session.closing || element.contains(event.relatedTarget)) return;
      if (event.relatedTarget === null && !document.hasFocus()) return;
      finish(session, { left: true });
    });
  }

  // Leaving the page does not always end an IME composition first.
  const committed = (session) => session.beforeComposition ?? session.parts.text.value;

  // intended says what the field now asks for. Nothing is asked of a mark that
  // has no words yet and none written.
  function intended(session, final) {
    const value = committed(session);
    const had = known.get(session.id);
    if (!session.id) return value.trim() === '' ? null : { create: value };
    // The last send may have succeeded even if its answer is late or lost.
    // Returning to the displayed words then needs a newer edit number.
    const confirmed = session.confirmed === session.edit.seq;
    if (had.kind === 'question') return confirmed && value === had.body ? null : { patch: { body: value } };
    if (value.trim() === '') {
      if (!final) return null;
      if (!had.quote) return had.body === '' ? null : { sectionEmpty: true };
      return !confirmed || had.kind === 'thought' ? { patch: { kind: 'highlight', body: '' } } : null;
    }
    if (confirmed && had.kind === 'thought' && value === had.body) return null;
    return { patch: { kind: 'thought', body: value } };
  }

  async function flush(session, { final = false, keepalive = false, leaving = false, restored = false } = {}) {
    if (session.closing) return { ok: true };
    // A page that is being left does not wait for a thought that is being made:
    // the words go in a send of their own, of the same id and the same edit, so
    // the server keeps them whichever of the two it is handed first.
    if (leaving && session.creating) return keepWhileLeaving(session);
    // A thought that is being made is waited for, so that what comes after it is
    // a change of that thought and not the making of a second.
    while (session.creating) await session.creating;
    if (session.closing) return { ok: true };
    clearTimeout(session.timer);
    const want = intended(session, final);
    if (session.facing) return { ok: false, unread: true };
    session.parts.said.hidden = true;
    if (!want) return { ok: true };
    if (want.sectionEmpty) {
      session.parts.text.value = known.get(session.id).body;
      status.say(strings.sectionNeedsWords, {
        action: { label: strings.delete, run: () => remove(session.id) },
      });
      return { ok: true };
    }
    const size = sizeOf(session);
    // A send that has to outlive the page can carry only so much.
    const survive = keepalive && size <= TOO_LONG;
    let result;
    session.edit.seq += 1;
    const seq = session.edit.seq;
    if (want.create !== undefined) {
      session.making = want.create;
      session.creating = keepSectionThought(session, want.create, { keepalive: survive }).finally(() => {
        session.creating = null;
      });
      result = await session.creating;
    } else {
      session.mine.add(plain(want.patch.body));
      result = await change('PATCH', session.id, { edit: { ...session.edit }, ...want.patch }, { mine: session.mine, keepalive: survive, immediate: leaving });
    }
    if (session.closing || result.silent) return { ok: true };
    if (result.unread) {
      face(session);
      return result;
    }
    if (!result.ok) {
      if (result.gone && !restored && committed(session) !== '') {
        return bringBack(session, { final, keepalive, leaving });
      }
      if (result.gone) {
        closeNow(session);
        return result;
      }
      session.failed = true;
      showFieldFailure(session, result);
      return result;
    }
    session.confirmed = Math.max(session.confirmed, seq);
    session.failed = false;
    return result;
  }

  async function keepWhileLeaving(session) {
    const body = committed(session);
    if (body.trim() === '' || body === session.making) return { ok: true };
    if (new Blob([body]).size > TOO_LONG) return { ok: false, status: 413 };
    session.edit.seq += 1;
    try {
      const request = { id: session.draftId, kind: 'thought', path, anchor: session.anchor, body, edit: { ...session.edit } };
      const answer = await send('POST', endpoint, request, { keepalive: true });
      return answer.status === 200 || answer.status === 201 ? { ok: true } : refused(answer);
    } catch {
      return { ok: false, status: 0 };
    }
  }

  // bringBack answers a mark that was deleted elsewhere while the reader was
  // writing in it. What was written is the newest thing said of the mark, so the
  // mark is brought back and the words are put on it; they are never dropped.
  async function bringBack(session, options) {
    const result = await change('PUT', session.id, {}, { exact: true, keepalive: options.keepalive, immediate: options.leaving });
    if (!result.ok) {
      session.failed = true;
      showFieldFailure(session, result);
      return result;
    }
    return flush(session, { ...options, restored: true });
  }

  async function keepSectionThought(session, body, { keepalive = false } = {}) {
    const id = session.id ?? session.draftId;
    const request = { id, kind: 'thought', path, anchor: session.anchor, body, edit: { ...session.edit } };
    let answer;
    try {
      answer = await send('POST', endpoint, request, { keepalive });
    } catch {
      try {
        answer = await send('GET', `${endpoint}/${id}`);
        if (answer.status !== 200) answer = await send('POST', endpoint, request, { keepalive });
      } catch {
        return { ok: false, status: 0 };
      }
    }
    if (answer.status !== 200 && answer.status !== 201) return refused(answer);
    if (hidden()) setShown(true);
    session.id = id;
    if (answer.status === 201) session.created = answer.json.seen;
    session.parts.element.dataset.mfield = id;
    draw(answer.json);
    return { ok: true, mark: answer.json };
  }

  // face shows the reader the words another page has written in the mark since,
  // beside their own, and asks which are to stay. Neither is lost by the choice:
  // the step it makes is taken back as any other is.
  function face(session) {
    session.facing = true;
    session.failed = true;
    session.before = asOf(session.id);
    const said = session.parts.said;
    const words = document.createElement('span');
    words.className = 'y-mfield__theirs';
    words.textContent = known.get(session.id).body;
    const act = (label, run) => {
      const element = document.createElement('button');
      element.type = 'button';
      element.className = 'y-mfield__retry';
      element.textContent = label;
      element.addEventListener('click', run);
      return element;
    };
    said.replaceChildren(
      strings.theirWords,
      words,
      act(strings.useMine, () => close(session)),
      ' ',
      act(strings.keepTheirs, () => abandon(session)),
    );
    said.setAttribute('role', 'alert');
    said.hidden = false;
  }

  // close is the reader saying they are done. Where they have been shown another
  // page's words it is their choice of their own.
  function close(session) {
    if (session.facing) {
      session.mine.add(plain(session.before.body));
      session.facing = false;
      session.failed = false;
    }
    return finish(session);
  }

  const sizeOf = (session) => new Blob([committed(session)]).size;

  function showFieldFailure(session, result) {
    const said = session.parts.said;
    said.textContent = '';
    said.hidden = false;
    said.setAttribute('role', 'alert');
    said.append(`${fmt(strings.notKept, reason(result, sizeOf(session)))} `);
    const retry = document.createElement('button');
    retry.type = 'button';
    retry.className = 'y-mfield__retry';
    retry.textContent = strings.retry;
    retry.addEventListener('click', () => {
      session.parts.text.focus({ preventScroll: true });
      flush(session);
    });
    said.append(retry);
  }

  function closeNow(session) {
    session.closing = true;
    clearTimeout(session.timer);
    layout.hold(standing(session), () => {
      if (session.note) session.note.hidden = false;
      session.parts.element.remove();
      if (field === session) field = null;
      layout.relayout();
    }, session.parts.element);
  }

  // standing is what has to stay where it is in the window when a field in the
  // text closes: the passage the reader has chosen since, or what they pressed.
  function standing(session) {
    if (!session.left) return null;
    return [getSelection().focusNode, press.on].map(elementAt).find((element) => element && within(prose, element)) ?? null;
  }

  // finish closes the field, unless what was written has not been kept. A field
  // that is left while it is being finished is finished once. left says the reader
  // has gone on to something else, which the closing takes nothing away from: not
  // the keyboard, not what they have chosen, not their place in the page.
  function finish(session, { left = false } = {}) {
    if (!session.finishing) session.left = left;
    session.finishing ??= finishOnce(session).finally(() => {
      session.finishing = null;
    });
    return session.finishing;
  }

  async function finishOnce(session) {
    if (session.closing) return;
    const result = await flush(session, { final: true });
    if (!result.ok && !result.gone) {
      if (!session.left) session.parts.text.focus();
      else if (session.facing) status.say(fmt(strings.notKept, reason(result)), { failed: true, action: { label: strings.edit, run: () => session.parts.text.focus() } });
      else status.say(fmt(strings.notKept, reason(result, sizeOf(session))), { failed: true, action: { label: strings.retry, run: () => finish(session, { left: true }) } });
      return;
    }
    // A press that is still down may be choosing the next passage, and the text
    // is not moved under it.
    if (session.left) await press.over;
    // A mark that was not there any more closed the field on the way.
    if (session.closing) return;
    closeNow(session);
    const { id, before, made } = session;
    const now = asOf(id);
    if (id && same(now, before)) givenBack(id, before);
    if (!now.deleted && !same(now, before)) {
      const emptied = now.kind === 'highlight';
      did({ id, what: emptied ? strings.whatToHighlight : strings.whatWords, said: emptied ? strings.nowHighlight : strings.kept, before });
    } else if (!now.deleted && made) {
      sayWithUndo(made);
    }
    if (session.left) readSelection();
    else leaveField(session);
  }

  // leaveField puts the keyboard on what was written, or back on the control the
  // field was opened from where nothing was or where the reader is still at a
  // question that the thought does not stand beside.
  function leaveField({ id, from }) {
    if (!asOf(id).deleted && !from?.closest('.y-predict')) focusMark(id);
    else if (document.activeElement === document.body) from?.focus({ preventScroll: true });
  }

  // abandon throws away what was written since the field opened, and says so with
  // a way back to it.
  async function abandon(session) {
    if (session.closing) return;
    clearTimeout(session.timer);
    session.closing = true;
    if (session.creating) await session.creating;
    if (queues.has(session.id)) await queues.get(session.id);
    const { before, edit, made } = session;
    // A save whose answer was lost may have reached the server. Send Cancel as
    // the last of this edit, keeping the same base and number on every retry.
    const sent = edit.seq > 0 && !session.facing;
    const id = session.id ?? (sent ? session.draftId : null);
    const base = { seen: before.seen ?? session.created, edit: { id: edit.id, seq: edit.seq + 1 } };
    const cancel = { id, before, base, typed: committed(session), made };
    const result = sent ? await cancelChange(cancel) : { ok: true };
    closeNow(session);
    reportCancel(cancel, result);
    leaveField(session);
  }

  async function cancelChange({ id, before, base, typed }) {
    // A section's first send left no version to cancel. Show what was kept
    // under its draft id and ask before taking that version away.
    if (!base.seen) {
      const answer = await send('GET', `${endpoint}/${id}`).catch(() => ({ status: 0 }));
      if (answer.status === 404) return { absent: true };
      if (answer.status !== 200 || !answer.json?.seen) return refused(answer);
      const mark = answer.json;
      show(mark);
      if (mark.deleted || mark.kind !== 'thought' || mark.body !== typed) return { stale: true };
      base.seen = mark.seen;
      return { confirm: true };
    }
    const result = await restore(id, before, base);
    if (!result.silent) return result;
    // This number was kept already. Check what is there before offering Undo.
    const now = await read(id).catch(() => null);
    if (!now) return { ok: false, status: 0 };
    return same(asOf(id), before) ? { ok: true } : { ok: false, stale: true };
  }

  function reportCancel(edit, result) {
    const { id, before, typed, made } = edit;
    if (id && result.ok) givenBack(id, before);
    if (result.absent) {
      status.say(strings.cancelled);
    } else if (result.gone || result.stale) {
      status.say(strings.cannotUndo);
    } else if (!result.ok) {
      // Retry against the version we tried to cancel, even after a refresh.
      const retry = () => inTurn(async () => {
        status.clear();
        reportCancel(edit, await cancelChange(edit));
      });
      if (result.confirm) status.say(strings.confirmCancel, { action: { label: strings.cancel, run: retry } });
      else status.say(fmt(strings.notCancelled, reason(result)), { failed: true, action: { label: strings.retry, run: retry } });
    } else if (id && typed.trim() !== '' && typed !== (before.body ?? '')) {
      const written = before.kind === 'question' ? { ...before, seen: undefined } : { kind: 'thought', resolved: false };
      const said = before.kind === 'highlight' ? strings.highlightKept : strings.cancelled;
      did({ id, what: strings.whatCancel, said, before: { ...written, body: typed } });
    } else if (made) {
      sayWithUndo(made);
    } else {
      status.say(strings.cancelled);
    }
  }

  // What is typed and not yet sent goes when the page is hidden or left.
  document.addEventListener('visibilitychange', () => {
    if (field && document.visibilityState === 'hidden') flush(field, { keepalive: true, leaving: true });
  });
  addEventListener('pagehide', () => {
    if (field) flush(field, { keepalive: true, leaving: true });
  });
  // A reader who closes the page with words that were not kept is told once.
  addEventListener('beforeunload', (event) => {
    if (field?.failed) event.preventDefault();
  });

  // A phone's keyboard comes up after the field has the focus, over the end of the
  // field and its buttons.
  window.visualViewport?.addEventListener('resize', () => {
    const { offsetTop, height, scale } = window.visualViewport;
    if (!field?.parts.element.contains(document.activeElement) || scale > 1.05) return;
    const box = field.parts.element.getBoundingClientRect();
    const under = Math.min(box.bottom + 8 - offsetTop - height, box.top - offsetTop);
    if (under > 0) scrollBy({ top: under, behavior: 'instant' });
  });

  // --- the selection and its toolbar --------------------------------------

  let captured = null;
  let framing = 0;

  function hideToolbar() {
    captured = null;
    toolbar.hidden = true;
  }

  // setBar puts one of the two bars at a place in the window, measured from the
  // box it is positioned in, which a table or a list may be.
  function setBar(bar, left, top) {
    const from = bar.offsetParent ?? prose;
    const box = from.getBoundingClientRect();
    const text = prose.getBoundingClientRect();
    const inside = Math.min(Math.max(left, text.left), Math.max(text.right - bar.offsetWidth, text.left));
    bar.style.setProperty('--bar-left', `${Math.round(inside - box.left - from.clientLeft)}px`);
    bar.style.setProperty('--bar-top', `${Math.round(top - box.top - from.clientTop)}px`);
  }

  function topClearance() {
    const header = document.querySelector('.y-header');
    const hdrBox = header && getComputedStyle(header).position !== 'static' ? header.getBoundingClientRect().bottom : 0;
    const bar = document.querySelector('.y-ttsbar, .y-notetools');
    const barBox = bar ? bar.getBoundingClientRect().bottom : 0;
    return Math.max(hdrBox, barBox > hdrBox && barBox < 240 ? barBox : 0) + 8;
  }

  function showToolbar(range) {
    const rects = range.getClientRects();
    const first = rects[0];
    const last = rects[rects.length - 1];
    if (!first || !last) return hideToolbar();
    const slot = slotFor(prose, range.endContainer);
    if (toolbar.parentNode !== slot.parent || toolbar.nextSibling !== slot.before) slot.parent.insertBefore(toolbar, slot.before);
    toolbar.hidden = false;
    // Prefer above the selection so the next line of prose stays unobstructed;
    // drop below only when there is insufficient clearance beneath header/lesson bar.
    const floor = topClearance();
    const above = first.top - 8 - toolbar.offsetHeight;
    const under = last.bottom + 8;
    const useAbove = above >= floor || under + toolbar.offsetHeight > innerHeight;
    const top = useAbove ? Math.max(above, floor) : under;
    const anchor = useAbove ? (first.left + first.right) / 2 : last.right;
    setBar(toolbar, anchor - toolbar.offsetWidth / 2, top);
  }

  function readSelection() {
    framing = 0;
    const selection = getSelection();
    const range = selection?.isCollapsed === false ? covered(prose, selection.getRangeAt(0)) : null;
    const got = range && capture(prose, range);
    if (!got) {
      hideToolbar();
      showActions();
      return;
    }
    captured = got;
    actions.hidden = true;
    // What is chosen is what the keys are for, not a mark the reader was at.
    const at = focusedMark();
    if (at && !range.intersectsNode(at)) at.blur();
    showToolbar(range);
  }

  document.addEventListener('selectionchange', () => {
    if (!framing) framing = requestAnimationFrame(readSelection);
  });

  // The buttons take the press without taking the selection.
  toolbar.addEventListener('pointerdown', (event) => event.preventDefault());
  toolbar.addEventListener('mousedown', (event) => event.preventDefault());
  toolbar.addEventListener('click', (event) => {
    const act = event.target.closest('[data-mbar]')?.dataset.mbar;
    const chosen = captured;
    if (!act || !chosen) return;
    if (act === 'highlight') {
      hideToolbar();
      highlight(chosen);
    } else if (act === 'question') {
      hideToolbar();
      ask(chosen);
    } else if (act === 'copy') {
      copyPassage(chosen);
    }
  });
  function moveToolbarFocus(bar, event) {
    if (!['ArrowRight', 'ArrowLeft', 'Home', 'End'].includes(event.key)) return;
    const buttons = [...bar.querySelectorAll('button:not([hidden])')];
    const at = buttons.indexOf(document.activeElement);
    if (at < 0 || buttons.length === 0) return;
    event.preventDefault();
    if (event.key === 'Home') buttons[0].focus();
    else if (event.key === 'End') buttons[buttons.length - 1].focus();
    else buttons[(at + (event.key === 'ArrowRight' ? 1 : -1) + buttons.length) % buttons.length].focus();
  }
  toolbar.addEventListener('keydown', (event) => moveToolbarFocus(toolbar, event));

  // --- what a highlight can do --------------------------------------------

  // A highlight has no note to carry its actions, so while it has focus they
  // stand above its words.
  const actions = document.createElement('div');
  actions.className = 'y-mbar';
  actions.hidden = true;
  actions.setAttribute('role', 'group');
  actions.setAttribute('aria-label', strings.actions);
  actions.lang = document.documentElement.lang;
  actions.dataset.markSkip = '';
  for (const [name, label, run] of [
    ['write', strings.writeThought, (id) => openField(id)],
    ['ask', strings.ask, (id) => turn(id, 'question')],
    ...(cite ? [['copy', strings.copy, (id) => copyMark(id)]] : []),
    ['delete', strings.delete, (id) => remove(id)],
  ]) {
    const act = document.createElement('button');
    act.type = 'button';
    act.className = 'y-mbar__act';
    act.dataset.act = name;
    act.textContent = label;
    act.addEventListener('click', () => {
      const id = actions.dataset.for;
      actions.hidden = true;
      if (id) run(id);
    });
    actions.append(act);
  }
  actions.addEventListener('keydown', (event) => moveToolbarFocus(actions, event));

  // Keep every piece of a multi-fragment mark (such as one spanning inline
  // code) lit continuously while any piece or its note holds focus.
  let focusedID = '';
  function syncFocusedPieces() {
    const active = document.activeElement?.closest?.('mark.y-mark[data-mark], .y-mnote[data-mnote]');
    const nextID = active ? (active.dataset.mark ?? active.dataset.mnote ?? '') : '';
    if (nextID === focusedID) return;
    if (focusedID) {
      for (const piece of piecesOf(focusedID)) delete piece.dataset.markFocused;
    }
    focusedID = nextID;
    if (focusedID) {
      for (const piece of piecesOf(focusedID)) piece.dataset.markFocused = '';
    }
  }

  // showActions puts them there, unless other words are chosen: the toolbar is for
  // those, and so are the keys.
  function showActions() {
    const piece = document.activeElement?.closest("mark.y-mark[data-kind='highlight'][tabindex]");
    if (!piece || field || captured || hidden()) return;
    const rects = piece.getClientRects();
    const first = rects[0];
    const last = rects[rects.length - 1];
    if (!first || !last) return;
    const slot = slotFor(prose, piece);
    if (actions.parentNode !== slot.parent || actions.nextSibling !== slot.before) slot.parent.insertBefore(actions, slot.before);
    actions.dataset.for = piece.dataset.mark;
    actions.hidden = false;
    const floor = topClearance();
    const above = first.top - actions.offsetHeight - 6;
    const top = above >= floor ? above : last.bottom + 6;
    setBar(actions, first.left, top);
  }
  let suppressActionsOnFocus = false;
  prose.addEventListener('focusin', () => {
    syncFocusedPieces();
    if (suppressActionsOnFocus) {
      suppressActionsOnFocus = false;
      return;
    }
    showActions();
  });
  prose.addEventListener('focusout', (event) => {
    requestAnimationFrame(syncFocusedPieces);
    if (actions.hidden) return;
    const to = event.relatedTarget;
    if (to instanceof Element && (actions.contains(to) || to.dataset?.mark === actions.dataset.for)) return;
    actions.hidden = true;
  });

  // Close margin-note More disclosure automatically after activating any action inside it.
  prose.addEventListener('click', (event) => {
    const btn = event.target.closest?.('.y-mnote__morelist button');
    const more = btn?.closest?.('details.y-mnote__more');
    if (more) more.open = false;
  });

  // A browser starts no selection on the first half of the first letter of
  // something that can be focused, so while the pointer is down a mark is plain
  // text. A press that did not drag puts the keyboard on it, or on its note,
  // where what can be done with it stands.
  let pressed = null;
  prose.addEventListener('pointerdown', (event) => {
    const piece = event.button === 0 && event.target.closest?.('mark.y-mark[tabindex]');
    if (!piece) return;
    pressed = { x: event.clientX, y: event.clientY };
    const was = piece.getAttribute('tabindex');
    piece.removeAttribute('tabindex');
    const up = new AbortController();
    const release = () => {
      up.abort();
      piece.setAttribute('tabindex', was);
    };
    addEventListener('pointerup', release, { signal: up.signal });
    addEventListener('pointercancel', release, { signal: up.signal });
  });
  prose.addEventListener('click', (event) => {
    const piece = event.target.closest?.('mark.y-mark[tabindex="0"]');
    if (!piece || !pressed || Math.hypot(event.clientX - pressed.x, event.clientY - pressed.y) >= 4) return;
    (noteOf(piece.dataset.mark) ?? piece).focus({ preventScroll: true });
  });

  // --- the section's own thought ------------------------------------------

  for (const control of article.querySelectorAll('[data-section-thought]')) {
    control.disabled = false;
    control.addEventListener('click', () => openField(null, { anchor: control.dataset.sectionAnchor, from: control }));
  }

  // --- keys ---------------------------------------------------------------

  const focusedMark = () => {
    const active = document.activeElement;
    const container = active?.closest?.('mark.y-mark[tabindex], .y-mnote');
    return container === active ? container : null;
  };
  const idOfContainer = (element) => element.dataset.mark ?? element.dataset.mnote;

  marks.key = (event) => {
    const { key } = event;
    if (navigationKey(event)) return true;
    const container = focusedMark();
    const selection = getSelection();
    const hasSelection = Boolean(selection && !selection.isCollapsed && captured);
    if (key === 'h' || key === 'q') {
      if (hasSelection) {
        (key === 'h' ? highlight : ask)(captured);
        return true;
      }
      if (container) {
        const id = idOfContainer(container);
        if (key === 'h') openField(id);
        else turn(id, 'question');
        return true;
      }
      status.say(strings.selectFirst);
      return true;
    }
    if (key === 'c' && cite) {
      if (hasSelection) copyPassage(captured);
      else if (container) copyMark(idOfContainer(container));
      else status.say(strings.selectFirst);
      return true;
    }
    if (key === 'Enter' && container) {
      if (event.repeat) return true;
      openField(idOfContainer(container));
      return true;
    }
    if (key === 'r' && container?.dataset.kind === 'question') {
      resolve(idOfContainer(container), container.dataset.state !== 'resolved');
      return true;
    }
    if (key === 'Delete' || key === 'Backspace') {
      if (hasSelection) {
        status.say(strings.pressEscFirst);
        return true;
      }
      if (container) {
        if (!event.repeat) remove(idOfContainer(container));
        return true;
      }
    }
    return false;
  };

  marks.escape = () => {
    if (captured && getSelection()?.isCollapsed === false) {
      clearSelection();
      return true;
    }
    // From a highlight's action toolbar, close it and return focus to the highlight.
    if (!actions.hidden && actions.contains(document.activeElement)) {
      const id = actions.dataset.for;
      actions.hidden = true;
      const target = id ? piecesOf(id)[0] : null;
      if (target) {
        suppressActionsOnFocus = true;
        target.focus({ preventScroll: true });
        suppressActionsOnFocus = false;
      }
      return true;
    }
    // From an action of a note the keyboard goes back to the note.
    const note = document.activeElement.closest('.y-mnote');
    if (note && note !== document.activeElement) {
      const more = note.querySelector('.y-mnote__more');
      if (more) more.open = false;
      note.focus({ preventScroll: true });
      return true;
    }
    const container = focusedMark();
    if (container) {
      // From a mark the keyboard goes to the paragraph it is in, with the caret
      // after its words, to go on reading from there.
      const words = piecesOf(idOfContainer(container)).pop();
      const carrier = (words ?? container).closest(CARRIER);
      if (carrier && carrier !== prose) {
        carrier.setAttribute('tabindex', '-1');
        carrier.focus({ preventScroll: true });
        if (words) getSelection().collapse(words, words.childNodes.length);
        return true;
      }
    }
    if (status.shown()) {
      status.clear();
      return true;
    }
    return false;
  };

  marks.undo = () => {
    inTurn(undoLast);
    return true;
  };

  return marks;
}
