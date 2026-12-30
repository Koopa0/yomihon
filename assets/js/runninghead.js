// The running head: once the reader is in the note's first section, the header
// names the section being read, and a press on it opens the note's contents to
// go to another. Above that, over the note's own head and whatever the note
// says before its first section, there is no section to name, so nothing is
// named.
//
// Which section is being read is not decided here. The contents list in the
// popover is the contents' anatomy, so the module that marks the entry being
// read in the left column marks it in this list too and tells this module when
// the mark moves; the running head is a copy of the entry it marked, and is
// gone while none is.
//
// The popover is the browser's: the press names it, and opening, closing on
// Escape or a press outside, and handing focus back on Escape are all native.
// This adds the one return the browser leaves out, after a press outside that
// landed on nothing that takes focus, and closes the list when the reader
// picks a section from it.

export function initRunningHead() {
  const button = document.querySelector('[data-running-head]');
  const list = document.querySelector('[data-running-contents]');
  const popover = list?.closest('[popover]');
  // An engine without popovers would draw a press that opens nothing, so it
  // draws none, as a page with no script does.
  if (!button || !popover || !('popover' in HTMLElement.prototype)) return null;

  const title = button.querySelector('[data-running-head-title]');

  // follow copies the entry the contents module marked, and is what that
  // module calls each time the mark moves.
  function follow() {
    const entry = list.querySelector('a[aria-current="location"]');
    if (entry && title.textContent !== entry.textContent) title.textContent = entry.textContent;
    show(entry !== null);
  }

  function show(shown) {
    if (shown === button.hasAttribute('data-running-head-shown')) return;
    if (shown) {
      button.setAttribute('data-running-head-shown', '');
      return;
    }
    // A press that goes out of sight takes nothing with it: the list it
    // opened closes, and focus on it moves to the text rather than falling to
    // the document, which would start the next Tab from the top of the page.
    if (popover.matches(':popover-open')) popover.hidePopover();
    if (document.activeElement === button) document.getElementById('_y-main')?.focus({ preventScroll: true });
    button.removeAttribute('data-running-head-shown');
  }

  // The running head fades in and out as the reader moves through the note,
  // and is simply there or not when the page arrives somewhere by itself: a
  // reload or a kept place puts the reader mid-note before they have done
  // anything, and a head fading in then would be motion nobody caused. So it
  // fades only once the reader has moved, scrolled or pressed something.
  const moved = new AbortController();
  const fades = () => {
    button.setAttribute('data-running-head-fades', '');
    moved.abort();
  };
  for (const kind of ['wheel', 'touchstart', 'keydown', 'pointerdown']) {
    window.addEventListener(kind, fades, { capture: true, passive: true, signal: moved.signal });
  }

  // The press says whether its list is open. The browser exposes that state
  // itself; the attribute says it to whatever reads the markup.
  popover.addEventListener('toggle', (event) => {
    const open = event.newState === 'open';
    button.setAttribute('aria-expanded', String(open));
    if (open) return;
    // Escape and a pick from the list hand focus back to the press already. A
    // press outside has put focus where it landed, on a control or on the text
    // column, and it stays there: that is where the reader went, and a press
    // that took it back up to the header would make the next space bar open
    // the list again instead of turning the page. Only a press on something
    // that takes no focus leaves it nowhere, and then it goes back to the
    // press that opened the list rather than falling to the document.
    const focused = document.activeElement;
    if (focused && focused !== document.body && !popover.contains(focused)) return;
    if (button.hasAttribute('data-running-head-shown')) button.focus({ preventScroll: true });
  });

  // Picking a section goes there and closes the list; the jump itself is the
  // link's own.
  list.addEventListener('click', (event) => {
    if (event.target instanceof Element && event.target.closest('a[href^="#"]')) popover.hidePopover();
  });

  button.setAttribute('data-running-head-ready', '');
  return { follow };
}
