// Sidebar disclosure state, dual-mode Page/Library tabs, and filtering. Manual
// disclosure choices persist for the session, and so does the filter: a reader
// narrowing a folder of dated entries to one month and then opening a day found
// the box emptied and the whole folder back, and retyped the same seven
// characters once per entry they read. The narrowing is where they are, not
// what they just did.
import { initRailFilter } from './rail-filter.js';

export function initSidebar() {
  const rail = document.querySelector('.y-rail-left');
  const input = rail?.querySelector('[data-nav-filter]');
  const none = { canFocusFilter: () => false, focusFilter() {} };
  if (!rail) return none;

  const storageKey = 'yomihon.nav';
  const filterKey = 'yomihon.nav.filter';
  const tabs = [...rail.querySelectorAll('[data-rail-tab]')];
  const panes = [...rail.querySelectorAll('[data-rail-pane]')];
  if (tabs.length > 0 && panes.length > 0) {
    const activate = (target, focusTab = false) => {
      rail.dataset.railView = target;
      for (const tab of tabs) {
        const selected = tab.dataset.railTab === target;
        tab.setAttribute('aria-selected', String(selected));
        tab.tabIndex = selected ? 0 : -1;
        if (selected && focusTab) tab.focus();
      }
      for (const pane of panes) {
        pane.hidden = pane.dataset.railPane !== target;
      }
    };
    for (const tab of tabs) {
      tab.tabIndex = tab.getAttribute('aria-selected') === 'true' ? 0 : -1;
      tab.addEventListener('click', () => activate(tab.dataset.railTab));
      tab.addEventListener('keydown', (event) => {
        if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return;
        event.preventDefault();
        const at = tabs.indexOf(tab);
        let next = at;
        if (event.key === 'Home') next = 0;
        else if (event.key === 'End') next = tabs.length - 1;
        else next = (at + (event.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length;
        activate(tabs[next].dataset.railTab, true);
      });
    }
  }
  const state = input ? initRailFilter(rail, input) : null;
  state?.restore();

  function readDisclosureState() {
    if (state) return state.readDisclosureState();
    try {
      return JSON.parse(sessionStorage.getItem(storageKey) || '{}') || {};
    } catch {
      return {};
    }
  }

  rail.addEventListener('toggle', (event) => {
    const details = event.target;
    if (state?.filtering || !details.dataset?.key || details.hasAttribute('data-chain')) return;
    const stored = readDisclosureState();
    stored[details.dataset.key] = details.open;
    try {
      sessionStorage.setItem(storageKey, JSON.stringify(stored));
    } catch {
      // A refused write leaves the native disclosure usable on this page.
    }
  }, true);

  if (!input) return none;

  function rememberFilter() {
    try {
      if (input.value) sessionStorage.setItem(filterKey, input.value);
      else sessionStorage.removeItem(filterKey);
    } catch {
      // A refused write costs the narrowing on the next page, not this one.
    }
  }

  input.addEventListener('input', () => {
    state.applyFilter();
    rememberFilter();
  });
  const scope = rail.querySelector('[data-rail-pane="context"]') ?? rail;
  input.addEventListener('keydown', (event) => {
    if (event.isComposing) return;
    if (event.key === 'Enter') {
      event.preventDefault();
      scope.querySelector('a:not([hidden])')?.click();
    } else if (event.key === 'Escape') {
      if (!input.value.trim()) return;
      event.preventDefault();
      event.stopPropagation();
      input.value = '';
      state.applyFilter();
      rememberFilter();
      input.blur();
    }
  });

  return {
    canFocusFilter: () => !input.hidden && !input.closest('.y-railhead[hidden]'),
    focusFilter: () => {
      if (tabs.length > 0 && rail.dataset.railView !== 'context') {
        rail.querySelector('[data-rail-tab="context"]')?.click();
      }
      input.focus();
    },
  };
}
