// The left column as a drawer, wherever it cannot stand beside the text. The
// no-JS rail remains ordinary stacked content there; this enhancement owns
// inertness, focus containment, and restoration. Its open state is the root's
// data-nav and nothing else: it is never written to the cookie, which keeps
// only the choice made where the column stands beside the text.

// The widths at which the column is a drawer: below 1321 across both reading
// and list pages so Desk and Marks show the permanent library rail on desktop,
// and at every width on a page whose column is only a drawer. The stylesheet
// draws the panel from the same width.
export function drawerQuery(rail) {
  if (!rail || rail.hasAttribute('data-drawer-only')) return window.matchMedia('all');
  return window.matchMedia('(max-width: 1320px)');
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
  const phoneDrawer = window.matchMedia('(max-width: 720px)');
  const toggleButton = document.querySelector('[data-nav-toggle]');
  // What leaves the accessibility tree while the drawer acts as a modal. On
  // tablet/desktop widths the header stays reachable so clicking search closes
  // the drawer and the toggle stays visible; on phones the full-height drawer
  // covers the header, so obscured header siblings become inert while keeping
  // the toggle button's aria-expanded state observable.
  const background = [
    document.querySelector('#_y-main'),
    document.querySelector('.y-skiplink'),
  ].filter(Boolean);
  const headerSiblings = [...(document.querySelector('.y-header')?.children ?? [])]
    .filter((element) => element !== toggleButton);
  let closingCleanup = null;

  function isOpen() {
    return media.matches && root.dataset.nav === 'open';
  }

  function focusableElements() {
    if (!rail) return [];
    return [...rail.querySelectorAll('a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), summary, [contenteditable], [tabindex]:not([tabindex="-1"])')]
      .filter((element) => element.tabIndex >= 0 && !element.hidden && !element.closest('[hidden]') && element.getClientRects().length > 0);
  }

  function focusCycle() {
    return phoneDrawer.matches ? focusableElements() : [toggleButton, ...focusableElements()];
  }

  function setOpen(open) {
    const modal = open && media.matches && Boolean(rail);
    const hideHeader = modal && phoneDrawer.matches;
    root.dataset.nav = open ? 'open' : 'closed';
    syncSideButton();
    for (const region of background) region.inert = modal;
    for (const sibling of headerSiblings) sibling.inert = hideHeader;
    if (!rail) return;
    if (!media.matches) {
      rail.inert = false;
      rail.removeAttribute('aria-hidden');
      rail.removeAttribute('role');
      rail.removeAttribute('aria-modal');
      return;
    }
    rail.inert = !open;
    if (open) {
      rail.removeAttribute('aria-hidden');
      rail.setAttribute('role', 'dialog');
      rail.setAttribute('aria-modal', 'true');
    } else {
      rail.setAttribute('aria-hidden', 'true');
      rail.removeAttribute('role');
      rail.removeAttribute('aria-modal');
    }
  }

  const touch = window.matchMedia('(pointer: coarse)');

  function focusFirst() {
    const target = focusableElements().find((element) => !(touch.matches && element.matches('[data-nav-filter]'))) || rail;
    target?.focus();
  }

  function open() {
    if (!media.matches || !rail) return;
    closingCleanup?.abort();
    closingCleanup = null;
    delete root.dataset.navClosing;
    setOpen(true);
    focusFirst();
    const row = rail.querySelector('.ui-navitem[aria-current="page"]');
    if (row?.getBoundingClientRect().bottom > rail.getBoundingClientRect().bottom) row.scrollIntoView({ block: 'center', behavior: 'instant' });
  }

  function closeAndRestoreFocus() {
    closingCleanup?.abort();
    const controller = new AbortController();
    closingCleanup = controller;
    root.dataset.navClosing = '';
    setOpen(false);
    if (media.matches) toggleButton?.focus({ preventScroll: true });
    requestAnimationFrame(() => {
      if (isOpen() || controller.signal.aborted) return;
      const clear = () => {
        delete root.dataset.navClosing;
        controller.abort();
        if (closingCleanup === controller) closingCleanup = null;
      };
      toggleButton?.addEventListener('blur', clear, { once: true, signal: controller.signal });
      window.addEventListener('keydown', clear, { once: true, signal: controller.signal });
    });
  }

  function toggle() {
    if (!media.matches) return;
    if (isOpen()) closeAndRestoreFocus();
    else open();
  }

  function containFocus(event) {
    if (!isOpen() || event.key !== 'Tab') return;
    if (document.querySelector('dialog[open]')) return;
    const cycle = focusCycle();
    if (cycle.length === 0) return;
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
    rail.focus();
  }

  if (!rail || !toggleButton) {
    if (toggleButton) toggleButton.hidden = true;
    return { isNarrow: () => media.matches, isOpen, open, closeAndRestoreFocus, toggle };
  }

  rail.tabIndex = -1;
  setOpen(false);
  toggleButton.addEventListener('click', toggle);
  rail.querySelector('[data-drawer-close]')?.addEventListener('click', closeAndRestoreFocus);
  rail.addEventListener('click', (event) => {
    if (!isOpen() || event.defaultPrevented || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    const link = event.target.closest('a[href^="#"]');
    if (!link?.hash) return;
    const heading = document.getElementById(decodeURIComponent(link.hash.slice(1)));
    if (!heading?.closest('main')) return;
    setOpen(false);
    if (!heading.hasAttribute('tabindex')) heading.tabIndex = -1;
    heading.focus({ preventScroll: true });
  });
  document.querySelector('[data-nav-close]')?.addEventListener('click', closeAndRestoreFocus);
  window.addEventListener('keydown', containFocus);
  document.querySelector('.y-header [data-live-search-input]')?.addEventListener('focus', () => {
    if (isOpen()) setOpen(false);
  });
  const scrim = document.querySelector('.y-nav-scrim');
  media.addEventListener('change', () => {
    for (const element of [rail, scrim].filter(Boolean)) {
      for (const animation of element.getAnimations()) {
        if (animation instanceof CSSTransition) animation.finish();
      }
    }
    const inside = rail.contains(document.activeElement);
    setOpen(false);
    if (inside && (media.matches || root.dataset.rail !== 'open')) toggleButton.focus();
  });
  phoneDrawer.addEventListener('change', () => {
    if (isOpen()) setOpen(true);
  });
  window.addEventListener('pageshow', (event) => {
    if (event.persisted && isOpen()) setOpen(false);
  });

  return { isNarrow: () => media.matches, isOpen, open, closeAndRestoreFocus, toggle };
}
