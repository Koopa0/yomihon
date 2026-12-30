// The page that lists the reader's marks: resolving, copying and deleting one from
// its row, and copying the list.
//
// The page is the server's. After a change it is asked for again and the list in
// it takes the place of the one here, so a row is never drawn two ways.

import { copyFrom, reasonOf, refused, send } from './marks-send.js';
import { createStatus } from './marks-status.js';

const fmt = (text, value) => text.replace('%s', () => value);

export function initMarksList() {
  const region = document.querySelector('[data-marks-region]');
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
    const response = await fetch(location.href, { cache: 'no-store' });
    if (!response.ok) throw new Error(`the list answered ${response.status}`);
    const fresh = new DOMParser().parseFromString(await response.text(), 'text/html');
    region.replaceChildren(...fresh.querySelector('[data-marks-region]').childNodes);
    const count = (page) => page.querySelector('.y-shell2__left a[href="/marks"] .ui-navitem__count');
    count(document)?.replaceWith(count(fresh) ?? '');
  }

  // change is one change to a mark, made on what is read of it now, and once more
  // when another page was quicker.
  async function change(method, id, patch = {}) {
    const read = await send('GET', `${endpoint}/${id}`);
    let seen = read.json?.seen;
    if (!seen) return { gone: true };
    let answer;
    for (let attempt = 0; attempt < 2; attempt++) {
      answer = await send(method, `${endpoint}/${id}`, { seen, ...patch });
      if (answer.status === 200) return { ok: true };
      if (answer.json?.reason === 'gone') return { gone: true };
      if (answer.json?.reason !== 'stale') break;
      seen = answer.json.seen;
    }
    return refused(answer);
  }

  // undo takes back one change, or says that another page has already been there.
  const undo = (entry) => inTurn(async () => {
    undoable.splice(undoable.indexOf(entry), 1);
    const result = await change(entry.method, entry.id, entry.patch);
    if (!result.ok && !result.gone) {
      status.say(fmt(strings.notUndone, reasonOf(strings, result)), { failed: true });
      return;
    }
    await refresh();
    focusRow(rowOf(entry.id));
    status.say(result.ok ? fmt(strings.undone, entry.label) : strings.cannotUndo);
  });

  const acts = {
    resolve: { method: 'PATCH', patch: { resolved: true }, said: 'nowResolved', what: 'whatResolve', failed: 'notChanged', back: { method: 'PATCH', patch: { resolved: false } } },
    reopen: { method: 'PATCH', patch: { resolved: false }, said: 'askedUndo', what: 'whatReopen', failed: 'notChanged', back: { method: 'PATCH', patch: { resolved: true } } },
    delete: { method: 'DELETE', said: 'deleted', what: 'whatDelete', failed: 'notDeleted', back: { method: 'PUT' } },
  };

  const run = (act, id) => inTurn(async () => {
    const at = rows().findIndex((row) => row.dataset.markRow === id);
    const result = await change(act.method, id, act.patch);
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
    const entry = { id, label: strings[act.what], ...act.back };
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

  // A page the browser kept while the reader was in a note shows the marks as
  // they were before.
  addEventListener('pageshow', (event) => {
    if (event.persisted) inTurn(refresh);
  });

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
