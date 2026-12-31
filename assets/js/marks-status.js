// A change to a mark and the action that can undo it.
//
// It stays until the next thing is said, the reader dismisses it, or they have
// read on for a screen's length: nothing here takes it away on a timer, because a
// line that goes by itself is read by those who happened to look. What failed
// stays however far they go. A failure is a separate region with the alert role, so a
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
  // Where the keyboard was before it came to the line, which it goes back to
  // when the line goes with the keyboard in it.
  let from = null;
  element.addEventListener('focusin', (event) => {
    if (!element.contains(event.relatedTarget)) from = event.relatedTarget;
  });

  // A keyboard stop can be just inside the viewport. Move the notice to
  // the top corner instead of scrolling the reader away from their place.
  function avoidFocus() {
    const focus = document.activeElement;
    if ('idle' in element.dataset || !focus || focus === document.body || element.contains(focus)) return;
    if (!focus.matches?.(':focus-visible')) return;
    const box = focus.getBoundingClientRect();
    if (box.width === 0 && box.height === 0) return;
    const height = element.offsetHeight || 44;
    const dock = innerWidth <= 720 && innerHeight >= 540 && document.querySelector('.y-rail-left');
    const bottomTop = innerHeight - height - (dock ? 68 : 24);
    const hitsBottom = box.bottom > bottomTop && box.top < innerHeight;
    element.toggleAttribute('data-above', hitsBottom);
  }
  document.addEventListener('focusin', avoidFocus);

  let saidAt = 0;
  let scrollFrame = 0;
  addEventListener('scroll', () => {
    if (!scrollFrame) {
      scrollFrame = requestAnimationFrame(() => {
        scrollFrame = 0;
        avoidFocus();
      });
    }
    if (said.textContent === '' || element.contains(document.activeElement)) return;
    if (Math.abs(scrollY - saidAt) > innerHeight) clear();
  }, { passive: true });

  function clear() {
    const held = element.contains(document.activeElement);
    said.textContent = '';
    alert.textContent = '';
    act.hidden = true;
    act.textContent = '';
    run = null;
    close.hidden = true;
    element.dataset.idle = '';
    delete element.dataset.above;
    if (held) (from?.isConnected ? from : document.getElementById('_y-main')).focus({ preventScroll: true });
  }

  // say puts words in the line. action is a button beside them, which does what
  // its label says; failed puts the words where they are spoken at once.
  function say(text, { action = null, failed = false } = {}) {
    const held = document.activeElement === act;
    said.textContent = '';
    alert.textContent = '';
    (failed ? alert : said).textContent = text;
    saidAt = scrollY;
    run = action?.run ?? null;
    act.hidden = !action;
    act.textContent = action?.label ?? '';
    close.hidden = false;
    delete element.dataset.idle;
    if (held && !action) close.focus();
    avoidFocus();
  }

  // The second press of a double one would fall on what the first has put there:
  // the way back from what it just did.
  act.addEventListener('click', (event) => {
    if (event.detail < 2) run?.();
  });
  close.addEventListener('click', clear);
  return { say, clear, says: (text) => said.textContent === text, shown: () => !('idle' in element.dataset), element };
}
