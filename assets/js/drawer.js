// The left column as a drawer, wherever it cannot stand beside the text. The
// no-JS rail remains ordinary stacked content there; this enhancement owns
// inertness, focus containment, and restoration. Its open state is the root's
// data-nav and nothing else: it is never written to the cookie, which keeps
// only the choice made where the column stands beside the text.

// The pages whose block is a list, which is wider than a reading block and so
// leaves the column room beside it only on a wider window. The stylesheet names
// the same blocks in the panel rules under Responsive; the two have to agree.
const LIST_PAGES = '.y-main > :is(.y-home, .y-searchpage, .y-healthpage)';

// The widths at which the column is a drawer: below 1321 beside a reading
// block, below 1481 beside a list, and at every width on a page whose column is
// only a drawer. The stylesheet draws the panel from the same widths.
export function drawerQuery(rail) {
  if (!rail || rail.hasAttribute('data-drawer-only')) return window.matchMedia('all');
  return window.matchMedia(document.querySelector(LIST_PAGES) ? '(max-width: 1480px)' : '(max-width: 1320px)');
}

// The header's button acts on whichever form the column is in, and says so in
// the same words either way: aria-expanded is whether the drawer is open where
// the column is one, and whether the column stands beside the text where it is
// not; the tooltip names what a press will do from that state, with the key
// that does the same while single keys are on. Every write that can change one
// of those passes through here.
export function syncSideButton() {
  const root = document.documentElement;
  const button = document.querySelector('[data-nav-toggle]');
  const rail = document.querySelector('#_y-nav-rail');
  if (!button || !rail) return;
  const open = drawerQuery(rail).matches ? root.dataset.nav === 'open' : root.dataset.rail === 'open';
  const keys = root.dataset.singleKeyShortcuts !== 'off';
  button.setAttribute('aria-expanded', String(open));
  button.title = (open ? button.dataset.titleHide : button.dataset.titleShow) + (keys ? button.dataset.titleKey : '');
  if (keys) button.setAttribute('aria-keyshortcuts', '[');
  else button.removeAttribute('aria-keyshortcuts');
}

export function initDrawer() {
  const root = document.documentElement;
  const rail = document.querySelector('#_y-nav-rail');
  const media = drawerQuery(rail);
  const toggleButton = document.querySelector('[data-nav-toggle]');
  // What leaves the accessibility tree while the drawer acts as a modal. The
  // test is whether the region paints under the scrim: anything covered is
  // unreachable by sight and by pointer, so leaving it reachable by keyboard
  // and by screen reader is the mismatch. The header fails that test on
  // purpose — the button that opened the drawer sits above the scrim and is
  // the visible way back out, so it stays reachable. The skip link is here for
  // the opposite reason: it also paints above the scrim, but its destination is
  // in this list, so an open drawer would leave it offering a jump to somewhere
  // nobody can go.
  const background = [
    document.querySelector('#_y-main'),
    document.querySelector('.y-skiplink'),
  ].filter(Boolean);

  function isOpen() {
    return media.matches && root.dataset.nav === 'open';
  }

  function focusableElements() {
    if (!rail) return [];
    return [...rail.querySelectorAll('a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), summary, [contenteditable], [tabindex]:not([tabindex="-1"])')]
      .filter((element) => element.tabIndex >= 0 && !element.hidden && element.getClientRects().length > 0);
  }

  // What a Tab walks while the drawer is modal: the rail, and the button that
  // opened it. That button is named just above as the visible way back out,
  // and a cycle drawn around the rail alone withheld it from the one input
  // the cycle exists to serve — a reader on the keyboard could see the exit
  // and never arrive at it. It leads because it leads in the document, and
  // the rest of the header lies between it and the rail, which is why moving
  // between the two is decided here instead of left to the browser's own
  // order. Entering the drawer is a separate question with a separate answer:
  // opening it puts the reader in the rail, not on the button they just left.
  function focusCycle() {
    return [toggleButton, ...focusableElements()];
  }

  // An open drawer is a modal, so the page behind the scrim is not merely
  // dimmed: it leaves the accessibility tree, and a reading cursor can no
  // longer walk into an article it can no longer see. Inertness was treated as
  // the rail's own property — set on the rail while closed, never on anything
  // else while open — so the whole article stayed reachable behind a curtain
  // that only ever covered it visually.
  //
  // One expression decides it, and it is written before any early return: this
  // function leaves by three doors, and a door that skips the line is a page
  // left unusable after the drawer has closed.
  function setOpen(open) {
    const modal = open && media.matches && Boolean(rail);
    root.dataset.nav = open ? 'open' : 'closed';
    syncSideButton();
    for (const region of background) region.inert = modal;
    if (!rail) return;
    if (!media.matches) {
      rail.inert = false;
      rail.removeAttribute('aria-hidden');
      return;
    }
    rail.inert = !open;
    if (open) rail.removeAttribute('aria-hidden');
    else rail.setAttribute('aria-hidden', 'true');
  }

  // On a touch screen the filter is not where opening the drawer puts the
  // reader: focusing a field there raises the on-screen keyboard over the very
  // list the reader opened the drawer to look at. Focus goes to the first thing
  // after it instead, and the filter waits to be touched.
  const touch = window.matchMedia('(pointer: coarse)');

  function focusFirst() {
    const target = focusableElements().find((element) => !(touch.matches && element.matches('[data-nav-filter]'))) || rail;
    target?.focus();
  }

  function open() {
    if (!media.matches || !rail) return;
    setOpen(true);
    focusFirst();
    // The row of the page being read, placed only now: a closed drawer is not
    // drawn, so nothing could be scrolled in it.
    const row = rail.querySelector('.ui-navitem[aria-current="page"]');
    if (row?.getBoundingClientRect().bottom > rail.getBoundingClientRect().bottom) row.scrollIntoView({ block: 'center', behavior: 'instant' });
  }

  function closeAndRestoreFocus() {
    setOpen(false);
    if (media.matches) toggleButton?.focus();
  }

  function toggle() {
    if (!media.matches) return;
    if (isOpen()) closeAndRestoreFocus();
    else open();
  }

  // One rule for every position: while the drawer is modal, Tab steps along
  // the cycle and stops nowhere else. The edges used to be forced and the
  // middle left to the browser, which worked only while the cycle was one
  // contiguous subtree. With the exit button in it and the rest of the header
  // sitting between that button and the rail, an unforced step from the
  // button would have walked into the chrome behind the scrim — so the step
  // itself is what this owns, and the wrap is just the step at the end.
  //
  // Focus the cycle does not name is the page behind the scrim, a header
  // control beside the exit, or the rail itself holding focus because it had
  // nothing focusable to offer: Tab enters at the near edge rather than
  // carrying on through. The exit is in the cycle, so there is always an edge
  // to enter by.
  //
  // The query builds a list of what looks focusable; only the browser knows
  // what is. A row inside a collapsed disclosure reports a box and still
  // refuses focus — two rail rows in three, here — and the browser skips such
  // a row on its own, which is why leaving the middle to it used to work. Now
  // that every step is taken here, a step onto a refused row would land
  // nowhere, and the press after it would recompute the same position and
  // retry the same row for as long as the reader kept pressing. So each
  // landing is checked against the document, and a refusal moves on in the
  // same direction. Asking who holds focus is the one test that cannot drift
  // from the browser's rule; a list of the shapes it refuses would be a
  // second guess at that rule, which is how this list went wrong already.
  function containFocus(event) {
    if (!isOpen() || event.key !== 'Tab') return;
    if (document.querySelector('dialog[open]')) return;
    const cycle = focusCycle();
    const step = event.shiftKey ? -1 : 1;
    const from = cycle.indexOf(document.activeElement);
    let index = from < 0
      ? (event.shiftKey ? cycle.length - 1 : 0)
      : (from + step + cycle.length) % cycle.length;
    event.preventDefault();
    for (let tried = 0; tried < cycle.length; tried += 1) {
      cycle[index].focus();
      if (document.activeElement === cycle[index]) return;
      index = (index + step + cycle.length) % cycle.length;
    }
    // Nothing in the cycle would take focus. Parking it on the rail keeps the
    // reader inside the drawer they can still see and still leave by Escape,
    // rather than stranded on whatever the page behind the scrim last held.
    rail.focus();
  }

  if (!rail || !toggleButton) {
    if (toggleButton) toggleButton.hidden = true;
    return { isNarrow: () => media.matches, isOpen, open, closeAndRestoreFocus, toggle };
  }

  rail.tabIndex = -1;
  setOpen(false);
  toggleButton.addEventListener('click', toggle);
  document.querySelector('[data-nav-close]')?.addEventListener('click', closeAndRestoreFocus);
  window.addEventListener('keydown', containFocus);
  // What the header's search finds is drawn where the scrim lies.
  document.querySelector('.y-header [data-live-search-input]')?.addEventListener('focus', () => {
    if (isOpen()) setOpen(false);
  });
  // Crossing the width closes the drawer. Focus inside the column goes back to
  // the button when the column it is in stops being drawn: a drawer that has
  // just closed, or a panel the reader had folded, which leaves the tree.
  media.addEventListener('change', () => {
    // The window changing the column's form is no press of the reader's, and
    // the fold's fade answers a press. A folded column that a wider window turns
    // from the drawer into the panel beside the text starts that fade from the
    // drawer's full opacity: the browser has written the new form's style, and
    // started the fade, before it tells a script the window crossed the width,
    // and what is left is a ghost of the column over the page for the length of
    // the fade. So the crossing puts every fade the column is running at its
    // end, before a frame is drawn.
    for (const animation of rail.getAnimations()) {
      if (animation instanceof CSSTransition) animation.finish();
    }
    const inside = rail.contains(document.activeElement);
    setOpen(false);
    if (inside && (media.matches || root.dataset.rail !== 'open')) toggleButton.focus();
  });

  return { isNarrow: () => media.matches, isOpen, open, closeAndRestoreFocus, toggle };
}
