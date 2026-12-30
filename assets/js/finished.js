// Say that a note is finished, or that it is not, and draw it where the page
// shows it: the control at the end of the note, and the sign on the note's rows
// in the course and in the sidebar.
//
// A page the browser shows again is the page of the visit before, so which notes
// are finished is also read back from the server whenever a page is shown, and
// drawn as it is now.

import { lapse } from './mark.js';

export function initFinished() {
  const endpoint = document.querySelector('[data-finished-endpoint]')?.dataset.finishedEndpoint;
  if (!endpoint) return;
  const control = document.querySelector('[data-finish-control]');
  const button = control?.querySelector('button');
  const signs = document.querySelectorAll('[data-finished-note]');
  if (!control && signs.length === 0) return;

  const drawControl = (finished) => button?.setAttribute('aria-pressed', String(finished));

  // How many times this document has said so. A reading that began before a
  // press is older than the press, and is not drawn after it.
  let presses = 0;

  async function recall() {
    const asked = presses;
    let finished;
    try {
      const response = await fetch(endpoint, { cache: 'no-store', headers: { Accept: 'application/json' } });
      if (response.status !== 200) return;
      finished = new Set(await response.json());
    } catch {
      return;
    }
    if (presses !== asked) return;
    if (control) drawControl(finished.has(control.dataset.finishControl));
    for (const sign of signs) sign.hidden = !finished.has(sign.dataset.finishedNote);
  }

  button?.addEventListener('click', async () => {
    if (button.getAttribute('aria-disabled') === 'true') return;
    button.setAttribute('aria-disabled', 'true');
    presses += 1;
    const path = control.dataset.finishControl;
    const finished = button.getAttribute('aria-pressed') !== 'true';
    let stored = false;
    try {
      const response = await fetch(`${endpoint}/${path.split('/').map(encodeURIComponent).join('/')}`, {
        method: finished ? 'PUT' : 'DELETE',
      });
      stored = response.ok;
    } catch {
      stored = false;
    }
    button.removeAttribute('aria-disabled');
    if (!stored) {
      const said = control.querySelector('.y-reply');
      said.dataset.replyTone = 'refused';
      said.textContent = control.dataset.finishFailed;
      lapse(said);
      return;
    }
    drawControl(finished);
    for (const sign of signs) {
      if (sign.dataset.finishedNote === path) sign.hidden = !finished;
    }
  });

  recall();
  window.addEventListener('pageshow', (event) => {
    if (event.persisted) recall();
  });
}
