// The page that lists the reader's marks: resolving, copying and deleting one from
// its row, and copying the list.
//
// The page is the server's. After a change it is asked for again and the list in
// it takes the place of the one here, so a row is never drawn two ways.

import { copyFrom, plain, reasonOf, refused, send } from './marks-send.js';
import { createStatus } from './marks-status.js';
import { pageNow, whenShownAgain } from './shown.js';

const fmt = (text, value) => text.replace('%s', () => value);

export function initMarksList() {
  const region = document.querySelector('[data-marks-region]');
  // Make the passage a larger tap target without turning a drag to select
  // the reader's own words into a link drag. The title is the one tab stop.
  const list = region ?? document.querySelector('[data-home-block="marks"]');
  list?.addEventListener('click', (event) => {
    const text = event.target.closest('.y-openitem__opening, .y-openitem__words, .y-openitem__from');
    if (!text || !getSelection()?.isCollapsed) return;
    text.closest('.y-openitem')?.querySelector('a.y-openitem__name')?.click();
  });
  if (!region) return null;
  const strings = JSON.parse(region.dataset.marksStrings);
  const endpoint = region.dataset.marksEndpoint;
  const status = createStatus(document.querySelector('[data-marks-status]'));
  const undoable = [];
  // One change at a time: each is made on what the one before it left.
  let last = Promise.resolve();
  const inTurn = (run) => {
    last = last.then(run, run).catch(() => status.say(fmt(strings.notChanged, strings.reasonNoAnswer), { failed: true }));
    return last;
  };

  const rows = () => [...region.querySelectorAll('[data-mark-row]')];
  const rowOf = (id) => rows().find((row) => row.dataset.markRow === id);
  const focusRow = (row) => (row?.querySelector('a[href], [data-mark-act]') ?? document.getElementById('_y-main')).focus();

  async function refresh() {
    const fresh = await pageNow();
    if (!fresh) throw new Error('the list did not answer');
    const list = fresh.querySelector('[data-marks-region]');
    if (list.innerHTML === region.innerHTML) return;
    const at = document.activeElement.closest('[data-mark-row]')?.dataset.markRow;
    region.replaceChildren(...list.childNodes);
    if (at) focusRow(rowOf(at));
    const count = (page) => page.querySelector('.y-rail-left a[href="/marks"] .ui-navitem__count');
    count(document)?.replaceWith(count(fresh) ?? '');
  }

  // change is one change to a mark, made on what is read of it now, and once more
  // when another page was quicker. A mark is deleted only with the words its row
  // shows.
  async function change(method, id, patch = {}) {
    const shown = rowOf(id)?.querySelector('.y-openitem__words')?.textContent ?? '';
    let answer;
    for (let attempt = 0; attempt < 2; attempt++) {
      const read = await send('GET', `${endpoint}/${id}`);
      if (!read.json?.seen) return { gone: true };
      if (method === 'DELETE' && plain(read.json.body) !== shown) return { unread: true };
      answer = await send(method, `${endpoint}/${id}`, { seen: read.json.seen, ...patch });
      if (answer.status === 200) return { ok: true, base: read.json.seen, seen: answer.json.seen };
      if (answer.json?.reason === 'gone') return { gone: true };
      if (answer.json?.reason !== 'stale') break;
    }
    return refused(answer);
  }

  // undo takes back one change and nothing later, or says that the mark was
  // changed since. One that nothing answered is still there to be asked for again.
  const undo = (entry) => inTurn(async () => {
    if (!undoable.includes(entry)) return;
    const answer = await send(entry.method, `${endpoint}/${entry.id}`, { seen: entry.seen, ...entry.patch }).catch(() => ({ status: 0 }));
    const undone = answer.status === 200;
    if (!undone && answer.status !== 409 && answer.status !== 404) {
      status.say(fmt(strings.notUndone, reasonOf(strings, refused(answer))), { failed: true, action: { label: strings.undo, run: () => undo(entry) } });
      return;
    }
    undoable.splice(undoable.indexOf(entry), 1);
    // What the undo left is what a change this one was made on is taken back from.
    const before = undoable.find((one) => one.id === entry.id && one.seen === entry.base);
    if (undone && before) before.seen = answer.json.seen;
    await refresh();
    focusRow(rowOf(entry.id));
    status.say(undone ? fmt(strings.undone, entry.label) : strings.cannotUndo);
  });

  const acts = {
    resolve: { method: 'PATCH', patch: { resolved: true }, said: 'nowResolved', what: 'whatResolve', failed: 'notChanged', back: { method: 'PATCH', patch: { resolved: false } } },
    reopen: { method: 'PATCH', patch: { resolved: false }, said: 'askedUndo', what: 'whatReopen', failed: 'notChanged', back: { method: 'PATCH', patch: { resolved: true } } },
    delete: { method: 'DELETE', said: 'deleted', what: 'whatDelete', failed: 'notDeleted', back: { method: 'PUT' } },
  };

  const run = (act, id) => inTurn(async () => {
    const at = rows().findIndex((row) => row.dataset.markRow === id);
    const result = await change(act.method, id, act.patch);
    if (result.unread) {
      await refresh();
      focusRow(rowOf(id));
      status.say(fmt(strings[act.failed], strings.reasonChanged), { failed: true });
      return;
    }
    if (!result.ok && !result.gone) {
      status.say(fmt(strings[act.failed], reasonOf(strings, result)), { failed: true });
      return;
    }
    await refresh();
    // The row may have gone, by being deleted or by no longer being of the kind
    // the list shows; the keyboard goes to the one that took its place.
    const left = rows();
    focusRow(rowOf(id) ?? left[Math.min(at, left.length - 1)]);
    if (!result.ok) return;
    const entry = { id, base: result.base, seen: result.seen, label: strings[act.what], ...act.back };
    undoable.unshift(entry);
    status.say(strings[act.said], { action: { label: strings.undo, run: () => undo(entry) } });
  });

  async function copy(url, said) {
    const copied = await copyFrom(url);
    status.say(copied ? said : strings.notCopied, { failed: !copied });
  }

  region.addEventListener('click', (event) => {
    const button = event.target.closest('button');
    if (!button) return;
    if (button.dataset.marksCopy) {
      copy(button.dataset.marksCopy, button.dataset.withheld !== undefined ? strings.copiedSome : strings.copied);
      return;
    }
    const id = button.closest('[data-mark-row]')?.dataset.markRow;
    const act = button.dataset.markAct;
    if (!id || !act) return;
    if (act === 'copy') copy(`${endpoint}/${id}/copy`, strings.copied);
    else run(acts[act], id);
  });

  whenShownAgain(() => inTurn(() => refresh().catch(() => {})));

  return {
    key: () => false,
    escape() {
      if (!status.shown()) return false;
      status.clear();
      return true;
    },
    undo() {
      if (undoable.length > 0) undo(undoable[0]);
      else status.say(strings.nothingToUndo);
      return true;
    },
  };
}
