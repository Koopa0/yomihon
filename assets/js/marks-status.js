// The line at the bottom of the page where a change to a mark says what it did.
//
// It stays until the next thing is said or the reader dismisses it: nothing here
// takes it away on a timer, because a line that goes by itself is read by those
// who happened to look. A failure is a separate region with the alert role, so a
// screen reader says it at once; everything else is polite.
//
// The two regions are in the page from the start and never taken out of it: a
// region that comes into the page with its words in it is not announced, so what
// is idle is drawn as nothing and not removed.

export function createStatus(element) {
  const said = element.querySelector('[data-mstatus-said]');
  const alert = element.querySelector('[data-mstatus-alert]');
  const act = element.querySelector('[data-mstatus-act]');
  const close = element.querySelector('[data-mstatus-close]');
  let run = null;

  function clear() {
    said.textContent = '';
    alert.textContent = '';
    act.hidden = true;
    act.textContent = '';
    run = null;
    close.hidden = true;
    element.dataset.idle = '';
  }

  // say puts words in the line. action is a button beside them, which does what
  // its label says; failed puts the words where they are spoken at once.
  function say(text, { action = null, failed = false } = {}) {
    said.textContent = '';
    alert.textContent = '';
    (failed ? alert : said).textContent = text;
    run = action?.run ?? null;
    act.hidden = !action;
    act.textContent = action?.label ?? '';
    close.hidden = false;
    delete element.dataset.idle;
  }

  // The second press of a double one would fall on what the first has put there:
  // the way back from what it just did.
  act.addEventListener('click', (event) => {
    if (event.detail < 2) run?.();
  });
  close.addEventListener('click', clear);
  return { say, clear, says: (text) => said.textContent === text, shown: () => !('idle' in element.dataset), element };
}
