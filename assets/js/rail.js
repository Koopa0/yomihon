// Only the persistent sidebar writes the preference. The modal drawer
// shares its toggle on small screens and keeps its state on the page.
import { drawerQuery } from './drawer.js';

export function initRail(preferences) {
  const root = document.documentElement;
  const rail = document.querySelector('#_y-nav-rail');
  const button = document.querySelector('[data-nav-toggle]');
  if (!rail || !button) {
    return { available: () => false, toggle() {}, expand() {} };
  }
  const media = drawerQuery(rail);

  function isCollapsed() {
    return root.dataset.rail === 'collapsed';
  }

  // The column can be opened or folded only where it stands beside the text.
  // Below that width the same press and the same key open the drawer, and a
  // fold written there would be a choice the reader never saw being made.
  function available() {
    return !media.matches;
  }

  function collapse() {
    if (!available() || isCollapsed()) return;
    preferences.writeRail('collapsed');
  }

  function expand() {
    if (!available() || !isCollapsed()) return;
    preferences.writeRail('open');
  }

  function toggle() {
    if (isCollapsed()) expand();
    else collapse();
  }

  button.addEventListener('click', () => {
    if (available()) toggle();
  });

  return { available, toggle, expand };
}
