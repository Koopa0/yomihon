// Behavior lock for the global shortcut boundary. The three printable-key
// actions are deliberately available without modifiers, while browser and OS
// chords remain untouched. Escape and the search chord are outside that
// printable-key guard and keep their roles: above a phone's width the chord
// puts the reader in the header's search field and Escape takes them out of
// it; on a phone, where the header has only the glass, the chord opens the
// search over the whole screen and Escape closes it. The switch for the
// printable keys is on the settings page, and the ? key opens the panel that
// lists them all.
//
// Env: YOMIHON_BASE, PAGE_PATH (a note with a drawer filter), and MUTATE.
// MUTATE=list prints every watched regression.
import { chromium } from 'playwright-core';

import { baseUrl as BASE } from './support/base.mjs';
const PAGE = process.env.PAGE_PATH || '/notes/Writing/lessons/long-rail/Rail%20lesson%2001.md';
const MUTATE = process.env.MUTATE || '';
const FILTER = '[data-nav-filter]';
const NAV_TOGGLE = '[data-nav-toggle]';
const DIALOG = '[data-search]';
const SEARCH_FIELD = '.y-searchfield [data-live-search-input]';
// Above this width the header's search is a field; at it and below, the glass.
const PHONE = 720;
const CONCEPT_SHEET = '[data-concept-sheet]';
const CONCEPT_TRIGGER = '[data-concept]';
const HELP_PANEL = '#_y-kbd-help';
const SETTINGS = '/preferences';
const SHORTCUT_FIELD = '[data-pref-field="shortcuts"]';
const shortcutOption = (value) => `${SHORTCUT_FIELD} input[value="${value}"]`;

// The single-key choice is pressed, never driven by a checked-state helper.
// The page puts the previous option back when the browser did not keep the
// new one, so a regression that refuses the new value leaves the choice exactly
// where it was — and a helper that insists the option moved throws there,
// before the assertion that would say which behaviour broke. Every call site
// reads the resulting state and names it, which is the check the helper was
// making and more.
const pickShortcuts = async (page, value) => {
  await page.goto(BASE + SETTINGS, { waitUntil: 'domcontentloaded' });
  await page.waitForSelector('html[data-js]');
  await page.locator(shortcutOption(value)).click();
};

const SITES = [
  'modified-printables-stay-native',
  'plain-filter-opens',
  'plain-filter-searches-where-nothing-filters',
  'plain-drawer-toggles',
  'open-sheet-holds-printables',
  'wide-key-folds-the-column-not-the-drawer',
  'wide-filter-escape-moves-nothing',
  'escape-dismisses',
  'composing-escape-stays-with-the-input',
  'command-palette-chord',
  'plain-help-toggles',
  'default-on',
  'disabled-printables-stay-native',
  'disabled-command-and-escape',
  'disabled-persists',
  'reenable-restores',
  'shortcut-focus-visible',
  'shortcut-control-reachable',
];

class LockFired extends Error {
  constructor(site, message) {
    super(message);
    this.site = site;
  }
}
class ProbeBroken extends Error {}
class NotApplied extends Error {}

const fail = (site, message) => {
  if (!SITES.includes(site)) throw new ProbeBroken(`BROKEN shortcut-contract: unknown assertion site ${site}`);
  throw new LockFired(site, `FAIL shortcut-contract: ${message}`);
};
const broken = (message) => { throw new ProbeBroken(`BROKEN shortcut-contract: ${message}`); };
const notApplied = (message) => { throw new NotApplied(`NOT-APPLIED shortcut-contract: ${message}`); };

const rewriteScript = (needle, replacement, moduleName = 'shortcuts.js') => async (page) => {
  let requests = 0;
  let matches = 0;
  await page.route(`**/${moduleName}{,?*}`, async (route) => {
    requests += 1;
    const response = await route.fetch();
    const original = await response.text();
    const count = original.split(needle).length - 1;
    matches += count;
    await route.fulfill({ response, body: count === 1 ? original.replace(needle, replacement) : original });
  });
  return () => {
    if (requests !== 1) return `runtime was requested ${requests} times, want exactly 1`;
    if (matches !== 1) return `runtime needle matched ${matches} times, want exactly 1`;
    return '';
  };
};

const rewriteDocument = (needle, replacement) => async (page) => {
  let requests = 0;
  let matches = 0;
  await page.route(`**${PAGE}`, async (route) => {
    requests += 1;
    const response = await route.fetch();
    const original = await response.text();
    const count = original.split(needle).length - 1;
    matches += count;
    await route.fulfill({ response, body: count === 1 ? original.replace(needle, replacement) : original });
  });
  return () => {
    if (requests !== 1) return `document was requested ${requests} times before the lock, want exactly 1`;
    if (matches !== 1) return `document needle matched ${matches} times, want exactly 1`;
    return '';
  };
};

const injectStyle = (css) => async (page) => {
  await page.addInitScript((rule) => {
    window.addEventListener('DOMContentLoaded', () => {
      const style = document.createElement('style');
      style.dataset.shortcutContractMutation = '';
      style.textContent = rule;
      document.head.append(style);
    }, { once: true });
  }, css);
  return async () => {
    const count = await page.locator('style[data-shortcut-contract-mutation]').count();
    return count === 1 ? '' : `injected style count was ${count}, want exactly 1`;
  };
};

// The help key's branch as it would read if it were moved up past a guard.
const HELP_FIRST = "    if (event.key === '?') { const help = document.getElementById('_y-kbd-help'); if (help) { event.preventDefault(); help.togglePopover(); } return; }\n";

const MUTATIONS = {
  'remove-modifier-guard': {
    target: 'modified-printables-stay-native',
    apply: rewriteScript('    if (event.metaKey || event.ctrlKey || event.altKey) return;\n', ''),
  },
  'disable-plain-filter': {
    target: 'plain-filter-opens',
    apply: rewriteScript("    if (event.key === '/') {", '    if (false) {'),
  },
  // The key silent again on a page that has nothing to narrow.
  'leave-the-filter-key-silent-without-a-filter': {
    target: 'plain-filter-searches-where-nothing-filters',
    apply: rewriteScript(
      '      event.preventDefault();\n      search.toggle();\n      return;\n    }\n    if (event.key === \'[\') {',
      '      return;\n    }\n    if (event.key === \'[\') {',
    ),
  },
  'disable-plain-drawer': {
    target: 'plain-drawer-toggles',
    apply: rewriteScript("    if (event.key === '[') {", '    if (false) {'),
  },
  // The help key answered before the modifier guard, so a chord the browser
  // or the system owns opens the panel instead.
  'answer-help-above-the-modifier-guard': {
    target: 'modified-printables-stay-native',
    apply: rewriteScript(
      '    if (event.metaKey || event.ctrlKey || event.altKey) return;\n',
      HELP_FIRST + '    if (event.metaKey || event.ctrlKey || event.altKey) return;\n',
    ),
  },
  // The help key answered before the guard that holds the single keys while
  // a field is being typed in or a dialog is open.
  'answer-help-above-the-dialog-guard': {
    target: 'open-sheet-holds-printables',
    apply: rewriteScript(
      "    if (typing || document.querySelector('dialog[open]')) return;\n",
      HELP_FIRST + "    if (typing || document.querySelector('dialog[open]')) return;\n",
    ),
  },
  'disable-plain-help': {
    target: 'plain-help-toggles',
    apply: rewriteScript("    if (event.key === '?') {", '    if (false) {'),
  },
  // The key opens the panel and never puts it away again.
  'open-help-on-every-press': {
    target: 'plain-help-toggles',
    apply: rewriteScript("      if (help.matches(':popover-open')) {", '      if (false) {'),
  },
  // Naming the search dialog by identity, which is how `[` and `/` used to
  // reach the drawer behind the concept sheet — the other showModal().
  'name-only-the-search-dialog': {
    target: 'open-sheet-holds-printables',
    apply: rewriteScript(
      "    if (typing || document.querySelector('dialog[open]')) return;\n",
      "    if (typing || search.isOpen()) return;\n",
    ),
  },
  // The key reaching the drawer at a width where the sidebar is a column. There
  // the key folds the column, and a page that opened the drawer as well would
  // have set the drawer's state under a column that is not one.
  'arm-the-drawer-key-at-every-width': {
    target: 'wide-key-folds-the-column-not-the-drawer',
    apply: rewriteScript('      if (drawer.isNarrow()) {', '      if (true) {'),
  },
  // The filter answering an Escape that dismisses nothing, which at this width
  // takes focus off the box for no change the reader asked for.
  'answer-escape-from-a-filter-with-nothing-to-clear': {
    target: 'wide-filter-escape-moves-nothing',
    apply: rewriteScript('      if (!input.value.trim()) return;\n', '', 'sidebar.js'),
  },
  'disable-global-escape': {
    target: 'escape-dismisses',
    apply: rewriteScript("    if (event.key === 'Escape') {", '    if (false) {'),
  },
  // The module reading keys again while an input method is still composing.
  'act-while-the-input-method-composes': {
    target: 'composing-escape-stays-with-the-input',
    apply: rewriteScript('    if (event.isComposing) return;\n', ''),
  },
  'disable-command-palette-chord': {
    target: 'command-palette-chord',
    apply: rewriteScript(
      "    if ((event.metaKey || event.ctrlKey) && (event.key === 'k' || event.key === 'K')) {",
      '    if (false) {',
    ),
  },
  'default-shortcuts-off': {
    target: 'default-on',
    apply: rewriteDocument('data-single-key-shortcuts="on"', 'data-single-key-shortcuts="off"'),
  },
  'ignore-disabled-preference': {
    target: 'disabled-printables-stay-native',
    apply: rewriteScript("    if (root.dataset.singleKeyShortcuts === 'off') return;\n", ''),
  },
  'disable-command-and-escape-with-printables': {
    target: 'disabled-command-and-escape',
    apply: rewriteScript(
      "    if ((event.metaKey || event.ctrlKey) && (event.key === 'k' || event.key === 'K')) {",
      "    if (root.dataset.singleKeyShortcuts === 'off') return;\n    if ((event.metaKey || event.ctrlKey) && (event.key === 'k' || event.key === 'K')) {",
    ),
  },
  'do-not-persist-shortcut-preference': {
    target: 'disabled-persists',
    apply: async (page) => {
      let requests = 0;
      let matches = 0;
      await page.route('**/preferences.js{,?*}', async (route) => {
        requests += 1;
        const response = await route.fetch();
        const original = await response.text();
        const placeholder = '$' + '{value}';
        const needle = `    document.cookie = \`yomihon_shortcuts=${placeholder};path=/;max-age=31536000;samesite=lax\`;\n`;
        const count = original.split(needle).length - 1;
        matches += count;
        await route.fulfill({ response, body: count === 1 ? original.replace(needle, '') : original });
      });
      return () => {
        if (requests !== 1) return `preferences runtime was requested ${requests} times, want exactly 1`;
        if (matches !== 1) return `shortcut-cookie needle matched ${matches} times, want exactly 1`;
        return '';
      };
    },
  },
  'never-reenable-single-keys': {
    target: 'reenable-restores',
    apply: async (page) => {
      let requests = 0;
      let matches = 0;
      await page.route('**/preferences.js{,?*}', async (route) => {
        requests += 1;
        const response = await route.fetch();
        const original = await response.text();
        const needle = '    shortcuts: writeShortcuts,\n';
        const count = original.split(needle).length - 1;
        matches += count;
        await route.fulfill({ response, body: count === 1 ? original.replace(needle, "    shortcuts: () => writeShortcuts('off'),\n") : original });
      });
      return () => {
        if (requests !== 1) return `preferences runtime was requested ${requests} times, want exactly 1`;
        if (matches !== 1) return `reenable needle matched ${matches} times, want exactly 1`;
        return '';
      };
    },
  },
  'remove-shortcut-focus-ring': {
    target: 'shortcut-focus-visible',
    apply: injectStyle('.y-preffield__options input:focus-visible{outline:none!important}'),
  },
  'push-shortcut-control-off-the-page': {
    target: 'shortcut-control-reachable',
    // Scoped to the narrow viewport the site measures. Pushed off at every
    // width it would also stop the probe pressing the control earlier on,
    // and the run would exit 1 from a timeout instead of from the assertion
    // this aims at — an exit code that proves nothing.
    apply: injectStyle(`@media(max-width:520px){${SHORTCUT_FIELD}{position:fixed!important;left:-10000px!important}}`),
  },
  'hide-what-the-keys-cost': {
    target: 'shortcut-control-reachable',
    apply: injectStyle(`${SHORTCUT_FIELD} .y-preffield__note{display:none!important}`),
  },
};

for (const [name, mutation] of Object.entries(MUTATIONS)) {
  if (!SITES.includes(mutation.target)) {
    console.error(`shortcut-contract: mutation ${name} aims at unknown site ${mutation.target}`);
    process.exit(2);
  }
}
for (const site of SITES) {
  if (!Object.values(MUTATIONS).some((mutation) => mutation.target === site)) {
    console.error(`shortcut-contract: assertion site ${site} has no mutation`);
    process.exit(2);
  }
}

if (MUTATE === 'list') {
  for (const name of Object.keys(MUTATIONS)) console.log(name);
  process.exit(0);
}
if (MUTATE && !Object.hasOwn(MUTATIONS, MUTATE)) {
  console.error(`shortcut-contract: unknown MUTATE mode ${MUTATE}`);
  process.exit(2);
}

const dispatch = (page, type, key, modifiers = {}) => page.evaluate(({ type, key, modifiers }) => {
  const event = new KeyboardEvent(type, {
    key,
    bubbles: true,
    cancelable: true,
    repeat: false,
    ...modifiers,
  });
  const accepted = window.dispatchEvent(event);
  return { defaultPrevented: event.defaultPrevented || !accepted };
}, { type, key, modifiers });

const state = (page) => page.evaluate(({ dialog, filter, help, field }) => ({
  nav: document.documentElement.dataset.nav,
  rail: document.documentElement.dataset.rail,
  shortcuts: document.documentElement.dataset.singleKeyShortcuts,
  dialogOpen: Boolean(document.querySelector(dialog)?.open),
  fieldFocused: document.activeElement === document.querySelector(field),
  filterFocused: document.activeElement === document.querySelector(filter),
  helpOpen: Boolean(document.querySelector(help)?.matches(':popover-open')),
}), {
  dialog: DIALOG,
  filter: FILTER,
  help: HELP_PANEL,
  field: SEARCH_FIELD,
});

// What the search chord should have done at this width, read off a state: the
// field focused and no dialog above a phone, the dialog open on one.
const searchAnswered = (reading, width) => (width > PHONE
  ? reading.fieldFocused && !reading.dialogOpen
  : reading.dialogOpen && !reading.fieldFocused);
const searchQuiet = (reading) => !reading.fieldFocused && !reading.dialogOpen;
const searchWords = (reading) => `field focused=${reading.fieldFocused}, dialog open=${reading.dialogOpen}`;

// Which option of the single-key choice the settings page shows in force.
const shownChoice = (page) => page.evaluate((field) => (
  document.querySelector(`${field} input:checked`)?.value ?? null
), SHORTCUT_FIELD);

const press = async (page, key, modifiers = {}) => {
  const result = await dispatch(page, 'keydown', key, modifiers);
  await dispatch(page, 'keyup', key, modifiers);
  return result;
};

const browser = await chromium.launch({ channel: 'chrome', headless: true });
let proof = null;
try {
  // The column is kept open by its cookie: the wide [ below folds it and puts
  // it back, and a reader who never chose meets it already folded.
  const context = await browser.newContext({ viewport: { width: 800, height: 800 } });
  await context.addCookies([{ name: 'yomihon_rail', value: 'open', url: BASE }]);
  const page = await context.newPage();
  proof = MUTATE ? await MUTATIONS[MUTATE].apply(page) : null;
  await page.goto(BASE + PAGE, { waitUntil: 'domcontentloaded' });
  await page.waitForSelector('html[data-js][data-nav="closed"]');
  if (proof) {
    const issue = await proof();
    if (issue) notApplied(`${MUTATE}: ${issue}`);
  }

  const initial = await state(page);
  if (await page.locator(FILTER).count() !== 1) broken('the fixture has no single drawer filter');
  if (await page.locator(DIALOG).count() !== 1) broken('the fixture has no single search dialog');
  if (await page.locator(HELP_PANEL).count() !== 1) broken('the page has no single keyboard help panel');
  if (initial.shortcuts !== 'on') {
    fail('default-on', `default rendered shortcuts=${initial.shortcuts}`);
  }

  const modified = [
    { name: 'Meta', values: { metaKey: true } },
    { name: 'Control', values: { ctrlKey: true } },
    { name: 'Alt', values: { altKey: true } },
  ];
  for (const { name, values } of modified) {
    for (const [key, typed] of [['/', {}], ['[', {}], ['?', { shiftKey: true }]]) {
      const chord = { ...values, ...typed };
      const result = await dispatch(page, 'keydown', key, chord);
      const during = await state(page);
      await dispatch(page, 'keyup', key, chord);
      if (result.defaultPrevented || during.nav !== 'closed' || during.filterFocused || during.helpOpen) {
        fail('modified-printables-stay-native', `${name}+${key} was captured by a printable shortcut`);
      }
    }
  }

  const slash = await dispatch(page, 'keydown', '/');
  let after = await state(page);
  if (!slash.defaultPrevented || after.nav !== 'open' || !after.filterFocused) {
    fail('plain-filter-opens', `plain / left nav=${after.nav}, filterFocused=${after.filterFocused}, prevented=${slash.defaultPrevented}`);
  }
  await page.locator(NAV_TOGGLE).click();
  await page.waitForFunction(() => document.documentElement.dataset.nav === 'closed');

  const bracket = await dispatch(page, 'keydown', '[');
  after = await state(page);
  if (!bracket.defaultPrevented || after.nav !== 'open') {
    fail('plain-drawer-toggles', `plain [ left nav=${after.nav}, prevented=${bracket.defaultPrevented}`);
  }
  await press(page, '[');
  if ((await state(page)).nav !== 'closed') fail('plain-drawer-toggles', 'the second plain [ did not close the drawer');

  // The single-key block used to name the search dialog by identity, so the
  // other showModal() — the concept sheet — left `/` and `[` reaching the
  // drawer behind it. `[` opened the rail under the modal; `/` swallowed
  // the key and asked an inert filter to take focus. Any open dialog holds
  // those keys. The hover card is a popover and is not in this test.
  //
  // Each key is asked on its own opening of the sheet, from a closed
  // drawer: `/` also opens the rail, and asking `[` after that would be
  // asking a toggle to close what `/` had just opened.
  if (await page.locator(CONCEPT_SHEET).count() !== 1) broken('the fixture has no single concept sheet');
  if (await page.locator(CONCEPT_TRIGGER).count() < 1) broken('the fixture has no concept trigger');
  const openConceptSheet = async () => {
    await page.locator(CONCEPT_TRIGGER).first().click();
    await page.waitForFunction((sel) => Boolean(document.querySelector(sel)?.open), CONCEPT_SHEET);
  };
  const closeConceptSheet = async () => {
    await page.evaluate((sel) => {
      const sheet = document.querySelector(sel);
      if (sheet?.open) sheet.close();
    }, CONCEPT_SHEET);
    if ((await state(page)).nav === 'open') {
      await page.locator(NAV_TOGGLE).click();
      await page.waitForFunction(() => document.documentElement.dataset.nav === 'closed');
    }
  };

  await openConceptSheet();
  await dispatch(page, 'keydown', '[');
  after = await state(page);
  await dispatch(page, 'keyup', '[');
  if (after.nav !== 'closed') {
    fail('open-sheet-holds-printables', `plain [ through an open concept sheet left nav=${after.nav}`);
  }
  await closeConceptSheet();

  await openConceptSheet();
  const focusBeforeSlash = await page.evaluateHandle(() => document.activeElement);
  await dispatch(page, 'keydown', '/');
  after = await state(page);
  const slashMovedFocus = await page.evaluate((el) => document.activeElement !== el, focusBeforeSlash);
  await dispatch(page, 'keyup', '/');
  // The lock asks that `/` leave focus where it was. On the named-dialog
  // regression the filter is inert, so focus already stays; the drawer
  // opening is the half that actually fires.
  if (slashMovedFocus || after.nav !== 'closed') {
    fail('open-sheet-holds-printables', `plain / through an open concept sheet left nav=${after.nav}, focusMoved=${slashMovedFocus}`);
  }
  await closeConceptSheet();

  await openConceptSheet();
  await dispatch(page, 'keydown', '?', { shiftKey: true });
  after = await state(page);
  await dispatch(page, 'keyup', '?', { shiftKey: true });
  if (after.helpOpen) {
    fail('open-sheet-holds-printables', 'plain ? through an open concept sheet opened the keyboard help over it');
  }
  await closeConceptSheet();

  // The chord at both of the header's shapes: the field above a phone's
  // width, the glass on a phone. The page is put back at this probe's width
  // afterwards, so the questions after this one are asked of the layout they
  // were written for.
  for (const width of [800, 390]) {
    await page.setViewportSize({ width, height: 800 });
    // The field is drawn exactly where the header has room for it; waited on
    // so the chord is asked of the shape this width draws.
    await page.waitForFunction(({ field, wide }) => (document.querySelector(field)?.offsetParent != null) === wide, { field: SEARCH_FIELD, wide: width > PHONE });
    for (const modifiers of [{ ctrlKey: true }, { metaKey: true }]) {
      for (const key of ['k', 'K']) {
        const chordModifiers = key === 'K' ? { ...modifiers, shiftKey: true } : modifiers;
        if (!searchQuiet(await state(page))) broken(`at ${width}px the search was already open before the chord`);
        const chord = await dispatch(page, 'keydown', key, chordModifiers);
        after = await state(page);
        if (!chord.defaultPrevented || !searchAnswered(after, width)) {
          fail('command-palette-chord', `at ${width}px the search chord left ${searchWords(after)}, prevented=${chord.defaultPrevented}, want ${width > PHONE ? 'the field focused' : 'the dialog open'}`);
        }
        await dispatch(page, 'keyup', key, chordModifiers);
        await press(page, 'Escape');
        after = await state(page);
        if (!searchQuiet(after)) fail('escape-dismisses', `at ${width}px Escape did not put the search away: ${searchWords(after)}`);
      }
    }
  }
  await page.setViewportSize({ width: 800, height: 800 });

  // A composing input method owns Escape: it is how a half-typed word is
  // abandoned, and the page taking it instead cancels nothing and closes
  // something the reader was still using. The composition flag is set on the
  // event here rather than driven by a real input method, which no headless
  // run has; what it exercises is the guard, not the platform.
  //
  // The drawer is what it is asked about, and the search dialog deliberately
  // is not. That dialog is opened with showModal(), so the browser closes it
  // on a real Escape through its own close request, whatever the page decides
  // — and a dispatched event runs no default action at all, so a synthetic
  // Escape could neither close it nor show that a real one would. An
  // assertion there would hold however the guard was written. Closing the
  // drawer has no browser behaviour behind it: the page is the only thing
  // that can do it, which is what makes a dispatched event able to tell.
  await page.locator(NAV_TOGGLE).click();
  await page.waitForFunction(() => document.documentElement.dataset.nav === 'open');
  await dispatch(page, 'keydown', 'Escape', { isComposing: true });
  after = await state(page);
  await dispatch(page, 'keyup', 'Escape', { isComposing: true });
  if (after.nav !== 'open') {
    fail('composing-escape-stays-with-the-input', `Escape during composition left nav=${after.nav}, want open`);
  }
  // And the same key, no longer composing, still closes it — otherwise the
  // assertion above would pass just as well on a page that had stopped
  // answering Escape at all.
  await press(page, 'Escape');
  after = await state(page);
  if (after.nav !== 'closed') {
    fail('composing-escape-stays-with-the-input', `Escape after a composition left nav=${after.nav}, want closed`);
  }

  // The ? key opens the panel that lists every key, and the same key puts it
  // away again. Shift is how the key is typed, and is not one of the
  // modifiers that hand a key back to the browser.
  const question = await dispatch(page, 'keydown', '?', { shiftKey: true });
  after = await state(page);
  await dispatch(page, 'keyup', '?', { shiftKey: true });
  if (!question.defaultPrevented || !after.helpOpen) {
    fail('plain-help-toggles', `plain ? left help open=${after.helpOpen}, prevented=${question.defaultPrevented}`);
  }
  await press(page, '?', { shiftKey: true });
  if ((await state(page)).helpOpen) fail('plain-help-toggles', 'the second plain ? left the help open');

  // The settings page shows the choice in force, and on a browser that never
  // made one that is on.
  await page.goto(BASE + SETTINGS, { waitUntil: 'domcontentloaded' });
  if (await page.locator(SHORTCUT_FIELD).count() !== 1) broken('the settings page has no single single-key choice');
  const shownAtFirst = await shownChoice(page);
  if (shownAtFirst !== 'on') fail('default-on', `the settings page shows the single keys ${shownAtFirst}, want on`);

  // Turned off on the settings page, the choice is what the next page is
  // drawn with: the cookie is the only way it reaches a page the server
  // writes, so a choice that was not kept is a reading page still answering
  // the keys.
  await pickShortcuts(page, 'off');
  await page.goto(BASE + PAGE, { waitUntil: 'domcontentloaded' });
  await page.waitForSelector('html[data-js][data-nav="closed"]');
  after = await state(page);
  if (after.shortcuts !== 'off') {
    fail('disabled-persists', `the reading page after choosing off rendered shortcuts=${after.shortcuts}`);
  }

  for (const [key, modifiers] of [['/', {}], ['[', {}], ['?', { shiftKey: true }]]) {
    const result = await dispatch(page, 'keydown', key, modifiers);
    const during = await state(page);
    await dispatch(page, 'keyup', key, modifiers);
    if (result.defaultPrevented || during.nav !== 'closed' || during.filterFocused || during.helpOpen) {
      fail('disabled-printables-stay-native', `disabled ${key} was captured`);
    }
  }

  const disabledChord = await dispatch(page, 'keydown', 'k', { ctrlKey: true });
  after = await state(page);
  if (!disabledChord.defaultPrevented || !searchAnswered(after, 800)) {
    fail('disabled-command-and-escape', `disabled Ctrl+K left ${searchWords(after)}, prevented=${disabledChord.defaultPrevented}`);
  }
  await dispatch(page, 'keyup', 'k', { ctrlKey: true });
  const disabledEscape = await press(page, 'Escape');
  after = await state(page);
  if (disabledEscape.defaultPrevented !== true || !searchQuiet(after)) {
    fail('disabled-command-and-escape', `disabled Escape left ${searchWords(after)}, prevented=${disabledEscape.defaultPrevented}`);
  }

  await page.reload({ waitUntil: 'domcontentloaded' });
  await page.waitForSelector('html[data-js][data-nav="closed"]');
  after = await state(page);
  if (after.shortcuts !== 'off') {
    fail('disabled-persists', `reload rendered shortcuts=${after.shortcuts}`);
  }
  const secondPage = await context.newPage();
  await secondPage.goto(BASE + '/', { waitUntil: 'domcontentloaded' });
  await secondPage.waitForSelector('html[data-js]');
  const secondState = await state(secondPage);
  if (secondState.shortcuts !== 'off') {
    fail('disabled-persists', `new page rendered shortcuts=${secondState.shortcuts}`);
  }
  await secondPage.goto(BASE + SETTINGS, { waitUntil: 'domcontentloaded' });
  const shownOff = await shownChoice(secondPage);
  if (shownOff !== 'off') fail('disabled-persists', `the settings page shows the single keys ${shownOff} after they were turned off`);
  await secondPage.close();

  await pickShortcuts(page, 'on');

  // A page with nothing to narrow is searched from the same key, wherever the
  // search is at that width.
  await page.goto(BASE + SETTINGS, { waitUntil: 'domcontentloaded' });
  await page.waitForSelector('html[data-js]');
  if (await page.locator(`${FILTER}, [data-list-filter]`).count() !== 0) broken('the settings page has a filter of its own');
  for (const width of [1280, PHONE]) {
    await page.setViewportSize({ width, height: 800 });
    const key = await press(page, '/');
    after = await state(page);
    if (!searchAnswered(after, width) || !key.defaultPrevented) {
      fail('plain-filter-searches-where-nothing-filters', `at ${width}px plain / left ${searchWords(after)}, prevented=${key.defaultPrevented}`);
    }
    await press(page, 'Escape');
  }
  await page.setViewportSize({ width: 800, height: 800 });

  await page.goto(BASE + PAGE, { waitUntil: 'domcontentloaded' });
  await page.waitForSelector('html[data-js][data-nav="closed"]');
  after = await state(page);
  if (after.shortcuts !== 'on') {
    fail('reenable-restores', `re-enabled state rendered shortcuts=${after.shortcuts}`);
  }
  const restoredBracket = await dispatch(page, 'keydown', '[');
  after = await state(page);
  if (!restoredBracket.defaultPrevented || after.nav !== 'open') {
    fail('reenable-restores', `re-enabled [ left nav=${after.nav}, prevented=${restoredBracket.defaultPrevented}`);
  }
  await dispatch(page, 'keyup', '[');
  await press(page, '[');

  // Above the width where the sidebar is a drawer the same key folds or
  // unfolds the column instead, so what is asked here is that it acts there
  // and that it acts on the column alone: the drawer's own state stays closed.
  // The column starts the way a reader who never chose finds it (folded, D94),
  // so the key is asked to turn it the other way rather than to fold it. The
  // media query is waited on rather than the drawer's own state, which reads
  // closed at both widths and would let this pass without the viewport ever
  // having changed. The second press puts the column back, so the questions
  // after this one are asked of the layout they were written for.
  //
  // The query flips before the drawer has been told: a script reading it sees
  // the new width at once, while the drawer's own change listener runs at the
  // next rendering update, and until it does the column is still the closed
  // drawer's, inert, and a focus asked of anything in it lands nowhere. Under
  // load that gap was long enough for the filter questions below to fall into
  // it, and the filter then "lost" a focus it had never been given. The column
  // standing free of the drawer's inertness is the state those questions need,
  // so that is what is waited on.
  await page.setViewportSize({ width: 1440, height: 800 });
  await page.waitForFunction(() => !window.matchMedia('(max-width: 1320px)').matches
    && document.querySelector('#_y-nav-rail')?.inert === false);
  const railBefore = (await state(page)).rail;
  if (!['open', 'collapsed'].includes(railBefore)) broken(`the wide column reads rail=${railBefore}, neither open nor folded`);
  const railTurned = railBefore === 'open' ? 'collapsed' : 'open';
  const wideBracket = await dispatch(page, 'keydown', '[');
  after = await state(page);
  await dispatch(page, 'keyup', '[');
  if (!wideBracket.defaultPrevented || after.nav === 'open' || after.rail !== railTurned) {
    fail('wide-key-folds-the-column-not-the-drawer', `wide [ from rail=${railBefore} left nav=${after.nav}, rail=${after.rail}, prevented=${wideBracket.defaultPrevented}, want rail=${railTurned}`);
  }
  await press(page, '[');
  after = await state(page);
  if (after.rail !== railBefore || after.nav === 'open') {
    fail('wide-key-folds-the-column-not-the-drawer', `the second wide [ left nav=${after.nav}, rail=${after.rail}, want the column back at ${railBefore}`);
  }
  // The filter questions below are about a filter the reader can type in,
  // which a folded column does not offer, so the column is unfolded for them
  // the way a reader would unfold it.
  if (after.rail !== 'open') {
    await press(page, '[');
    if ((await state(page)).rail !== 'open') broken('the wide [ did not unfold the column for the filter questions');
  }

  // At this width the filter's Escape has nothing behind it to fall through
  // to — the sidebar is simply present and there is no drawer to close — so
  // declining the key means the press does nothing at all, focus included.
  // That is the same rule read at a width where its effect is visible: a key
  // that dismisses nothing should not move the reader. Answering it here
  // emptied a box that was already empty and put focus somewhere the reader
  // had not asked for.
  //
  // The second half is what keeps the first from passing on a filter that had
  // stopped reading Escape altogether.
  //
  // Where focus sits is the whole question, because moving it is the page's
  // own act and nothing else's. What the box then contains is not asked: a
  // browser may revert a field's text on Escape by itself, and an assertion
  // on the text failed here about one run in three for that reason alone —
  // it was reading the browser's behaviour and calling it this page's.
  const filterEscapeKeepsFocus = async (content) => {
    await page.locator(FILTER).fill(content);
    await page.locator(FILTER).focus();
    await page.locator(FILTER).press('Escape');
    return page.evaluate((selector) => document.activeElement === document.querySelector(selector), FILTER);
  };
  if (!(await filterEscapeKeepsFocus('   '))) {
    fail('wide-filter-escape-moves-nothing', 'Escape on a filter narrowing nothing took focus off the box');
  }
  if (await filterEscapeKeepsFocus('alpha')) {
    fail('wide-filter-escape-moves-nothing', 'Escape on a narrowing filter left focus in the box it had just cleared');
  }
  // The choice itself, reached the way a reader on the keyboard reaches it: a
  // focus ring the stylesheet took away would leave them pressing blind.
  await page.goto(BASE + SETTINGS, { waitUntil: 'domcontentloaded' });
  let reachedChoice = false;
  for (let step = 0; step < 80 && !reachedChoice; step += 1) {
    await page.keyboard.press('Tab');
    reachedChoice = await page.evaluate((field) => Boolean(document.activeElement?.closest(field)), SHORTCUT_FIELD);
  }
  if (!reachedChoice) fail('shortcut-control-reachable', 'the keyboard never reached the single-key choice on the settings page');
  const focusRing = await page.evaluate(() => {
    const style = getComputedStyle(document.activeElement);
    return { style: style.outlineStyle, width: style.outlineWidth, color: style.outlineColor };
  });
  if (focusRing.style === 'none' || Number.parseFloat(focusRing.width) <= 0 || focusRing.color === 'rgba(0, 0, 0, 0)') {
    fail('shortcut-focus-visible', `focused single-key option outline=${JSON.stringify(focusRing)}`);
  }

  // 360 has to reach the page as 360 pixels of room to lay out in. Where the
  // scrollbar keeps a column of its own, a 360-wide window leaves the page 345,
  // so the column is measured the way the layout sees it, from an element fixed
  // to the edges, and given back.
  await page.setViewportSize({ width: 360, height: 800 });
  const gutter = await page.evaluate(() => {
    const probe = document.createElement('div');
    probe.style.cssText = 'position:fixed;inset:0;visibility:hidden;pointer-events:none';
    document.body.appendChild(probe);
    const room = probe.getBoundingClientRect().width;
    probe.remove();
    return window.innerWidth - room;
  });
  if (gutter > 0) await page.setViewportSize({ width: 360 + gutter, height: 800 });
  const narrow = await page.evaluate((field) => {
    const control = document.querySelector(field);
    const sentence = control?.querySelector('.y-preffield__note');
    const box = control ? control.getBoundingClientRect() : null;
    return {
      box: box ? { left: box.left, right: box.right, width: box.width, height: box.height } : null,
      noteText: sentence ? sentence.textContent.trim() : '',
      noteVisible: sentence ? getComputedStyle(sentence).display !== 'none' : false,
    };
  }, SHORTCUT_FIELD);
  if (
    !narrow.box
    || narrow.box.width <= 0
    || narrow.box.height <= 0
    || narrow.box.left < 0
    || narrow.box.right > 360
    || !narrow.noteVisible
    || !narrow.noteText.includes('Esc')
  ) {
    fail('shortcut-control-reachable', `360px settings page: control=${JSON.stringify(narrow.box)}, noteVisible=${narrow.noteVisible}, note=${JSON.stringify(narrow.noteText)}`);
  }

  console.log('PASS shortcut-contract: the single keys are default-on, exact, and ? toggles the help; the choice on the settings page persists, is reversible, and is reachable with the keys it governs named; other keys remain available');
} catch (err) {
  if (err instanceof NotApplied) {
    console.error(err.message);
    console.log(`MUTATE-RESULT: not-applied ${MUTATE}`);
    process.exitCode = 2;
  } else if (err instanceof LockFired) {
    console.error(err.message);
    if (MUTATE) {
      const { target } = MUTATIONS[MUTATE];
      if (err.site === target) console.log(`MUTATE-RESULT: caught ${MUTATE}`);
      else console.error(`no catch: ${MUTATE} targets ${target}, but ${err.site} fired first`);
    }
    process.exitCode = 1;
  } else if (err instanceof ProbeBroken) {
    console.error(err.message);
    process.exitCode = 1;
  } else {
    console.error(err);
    process.exitCode = 1;
  }
} finally {
  await browser.close();
}
