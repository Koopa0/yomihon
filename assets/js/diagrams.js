// Mermaid enhancement. Diagram source remains visible unless the lazy,
// same-origin renderer successfully produces an SVG.
function decodeMermaidCode(raw) {
  return decodeURIComponent(raw.replace(/\+/g, ' '));
}

// The tallest and shortest a figure may ask its frame to be. A figure reports
// its own height, and nothing it reports may make the page unusable: a frame
// asking for a million pixels gets the ceiling, one asking for none the floor.
const FIGURE_HEIGHT_MIN = 48;
const FIGURE_HEIGHT_MAX = 8000;

// Figures are a vault's interactive HTML, each in a frame of its own. Only a
// frame the server drew for an approved figure runs script, and only those
// frames are spoken to or listened to: a figure without script cannot answer,
// and anything else posting to this page is not a figure.
function initFigures(preferences) {
  const scripted = () => document.querySelectorAll('iframe.figure-embed__frame[data-figure-scripts]');
  // The figure's origin is opaque, so the message has to be addressed to any
  // origin. It carries the theme name and nothing else.
  const tellTheme = (frame) => {
    const theme = preferences.theme() === 'dark' ? 'dark' : 'light';
    frame.contentWindow?.postMessage({ type: 'yomihon-theme', theme }, '*');
  };
  for (const frame of scripted()) tellTheme(frame);
  // Load does not bubble, so it is caught on the way down; a frame that loads
  // after this ran, or reloads, is told the theme again.
  document.addEventListener(
    'load',
    (event) => {
      const frame = event.target;
      if (frame instanceof HTMLIFrameElement && frame.matches('.figure-embed__frame[data-figure-scripts]')) {
        tellTheme(frame);
      }
    },
    true,
  );
  window.addEventListener('message', (event) => {
    // A sandboxed figure's origin is opaque and serializes as "null"; its
    // window is the one way to tell which frame spoke.
    if (event.origin !== 'null') return;
    const data = event.data;
    if (data === null || typeof data !== 'object' || data.type !== 'yomihon-figure-height') return;
    const height = data.height;
    if (typeof height !== 'number' || !Number.isFinite(height)) return;
    for (const frame of scripted()) {
      if (frame.contentWindow !== event.source) continue;
      const clamped = Math.min(FIGURE_HEIGHT_MAX, Math.max(FIGURE_HEIGHT_MIN, Math.round(height)));
      frame.setAttribute('height', String(clamped));
      return;
    }
  });
  return () => {
    for (const frame of scripted()) tellTheme(frame);
  };
}

// A mat holding a drawing wider than itself scrolls sideways, and so does a
// table wider than its room. A scroller that holds a frame, or one in a browser
// that does not make a scroller a stop of its own, cannot be reached from the
// keyboard, so one that overflows takes a place in the tab order; a mat is
// named by the drawing it holds so that place is said, and a table is read out
// as the table it is. The place is held only while it overflows: a stop that
// moves nothing is noise on every page where the drawing or the table fits.
// The name stays once given, since it describes the drawing and not the width.
function initMats() {
  if (typeof ResizeObserver === 'undefined') return;
  const mats = document.querySelectorAll('.mat, .y-tablewrap');
  if (mats.length === 0) return;
  const held = new WeakSet();
  const settle = (mat) => {
    const scrolls = mat.scrollWidth - mat.clientWidth > 1;
    if (scrolls === held.has(mat)) return;
    if (!scrolls) {
      held.delete(mat);
      mat.removeAttribute('tabindex');
      return;
    }
    held.add(mat);
    mat.setAttribute('tabindex', '0');
    const drawing = mat.firstElementChild;
    const name = (drawing?.getAttribute('alt') || drawing?.getAttribute('title') || '').trim();
    if (name !== '') {
      mat.setAttribute('role', 'group');
      mat.setAttribute('aria-label', name);
    }
  };
  // The mat changes size with the window and its drawing with its load, so both
  // are watched.
  const watch = new ResizeObserver((entries) => {
    for (const entry of entries) settle(entry.target.closest('.mat, .y-tablewrap'));
  });
  for (const mat of mats) {
    watch.observe(mat);
    if (mat.firstElementChild) watch.observe(mat.firstElementChild);
  }
}

// How tall each diagram came to, kept for this tab so that a page the reader
// comes back to is laid out with the diagram already that tall: the browser puts
// the reader's position back against the first layout, and a diagram drawn after
// that moves everything below it. The page's head reads this before that layout
// and holds each diagram's place; heights are only good for the window and
// settings they were measured in, so the layout is kept beside them.
const HEIGHTS_KEY = 'yomihon.diagramHeights';
const HEIGHTS_KEPT = 128;

function rememberHeights(blocks) {
  const root = document.documentElement;
  const layout = [innerWidth, root.dataset.textsize, root.dataset.font, root.dataset.rail].join('|');
  try {
    let kept = JSON.parse(sessionStorage.getItem(HEIGHTS_KEY) || 'null');
    if (kept?.layout !== layout) kept = { layout, heights: {} };
    for (const block of blocks) {
      const key = block.dataset.mermaidKey;
      const height = block.getBoundingClientRect().height;
      if (!key || !block.querySelector('svg') || height === 0) continue;
      delete kept.heights[key];
      kept.heights[key] = Math.round(height * 100) / 100;
    }
    const keys = Object.keys(kept.heights);
    for (const key of keys.slice(0, Math.max(0, keys.length - HEIGHTS_KEPT))) delete kept.heights[key];
    sessionStorage.setItem(HEIGHTS_KEY, JSON.stringify(kept));
  } catch {
    // A tab without storage keeps nothing; the next page draws its diagrams as it always did.
  }
}

// Resolve CSS light-dark() / color-mix() custom properties to concrete #rrggbb
// strings so Mermaid's color parser always reads the active paper and theme.
function resolveHex(probe, varName, fallback) {
  probe.style.color = `var(${varName})`;
  const raw = getComputedStyle(probe).color;
  const rgb = raw.match(/rgba?\((\d+),\s*(\d+),\s*(\d+)/);
  if (rgb) {
    return `#${[rgb[1], rgb[2], rgb[3]].map((n) => Number(n).toString(16).padStart(2, '0')).join('')}`;
  }
  const srgb = raw.match(/color\(srgb\s+([\d.]+)\s+([\d.]+)\s+([\d.]+)/);
  if (srgb) {
    return `#${[srgb[1], srgb[2], srgb[3]].map((n) => Math.round(Math.min(1, Math.max(0, Number(n))) * 255).toString(16).padStart(2, '0')).join('')}`;
  }
  return fallback;
}

// preferences reports the theme the reader is actually looking at and says when
// it moves. A diagram is drawn in that theme's colours, so it is part of the
// prose rather than chrome around it, and it cannot sit a frame behind the page
// it is printed on. A figure is told the theme too, so it can follow it.
export async function initDiagrams(preferences) {
  const retheme = initFigures(preferences);
  initMats();
  const blocks = document.querySelectorAll('.mermaid-diagram');
  if (blocks.length === 0) {
    preferences.onThemeChange(retheme);
    return;
  }

  const { default: mermaid } = await import('/static/mermaid.esm.min.mjs');

  // Ids are handed out across every drawing rather than within one: a redraw
  // renders while the diagram it replaces is still in the document, and the
  // renderer works under the id it is given.
  let next = 0;

  async function draw() {
    const styles = getComputedStyle(document.documentElement);
    const isDark = preferences.theme() === 'dark';
    const probe = document.createElement('span');
    probe.style.display = 'none';
    (document.body || document.documentElement).appendChild(probe);
    let fg;
    let fgMuted;
    let elevated;
    let mat;
    let panel;
    let outline;
    try {
      fg = resolveHex(probe, '--fg', isDark ? '#e0ded6' : '#1c1b18');
      fgMuted = resolveHex(probe, '--fg-muted', isDark ? '#a6a39a' : '#504e48');
      elevated = resolveHex(probe, '--elevated', isDark ? '#22221f' : '#fcfbf8');
      mat = resolveHex(probe, '--mat', isDark ? '#1b1b18' : '#ece8df');
      panel = resolveHex(probe, '--panel', isDark ? '#1c1c19' : '#f0ede7');
      outline = resolveHex(probe, '--outline', isDark ? '#8c877c' : '#827d73');
    } finally {
      probe.remove();
    }
    const fontSans = styles.getPropertyValue('--font-sans').trim() || 'system-ui, sans-serif';
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: 'strict',
      theme: 'base',
      themeVariables: {
        darkMode: isDark,
        background: mat,
        fontFamily: fontSans,
        fontSize: '14px',
        primaryColor: elevated,
        primaryTextColor: fg,
        primaryBorderColor: outline,
        secondaryColor: panel,
        secondaryTextColor: fg,
        secondaryBorderColor: outline,
        tertiaryColor: mat,
        tertiaryTextColor: fg,
        lineColor: fgMuted,
        textColor: fg,
        edgeLabelBackground: mat,
        clusterBkg: panel,
        clusterBorder: outline,
      },
      flowchart: {
        curve: 'basis',
        padding: 14,
        nodeSpacing: 44,
        rankSpacing: 52,
      },
      // A label carrying a line break is drawn as HTML by default, inside a
      // foreign object, and the unclosed break that produces is not well-formed
      // XML — which is what the parse below requires. Drawing labels as shapes
      // keeps every diagram in one grammar. This belongs at the top level: the
      // per-diagram setting of the same name is read too late to matter.
      htmlLabels: false,
    });

    for (const element of blocks) {
      // The placeholder carries the authored source twice, and the encoded copy
      // is the one that survives being drawn: the element's own text is what a
      // diagram replaces. So both the source to draw and the words that stand
      // in for it are read from the attribute, on the first drawing and on
      // every later one alike.
      const source = decodeMermaidCode(element.getAttribute('data-mermaid-code') || '');
      if (!source) continue;
      const id = `mermaid-diagram-${next++}`;
      try {
        const { svg } = await mermaid.render(id, source);
        const parsed = new DOMParser().parseFromString(svg, 'image/svg+xml');
        const svgElement = parsed.documentElement;
        if (svgElement.nodeName.toLowerCase() !== 'svg') {
          // The parse failed and handed back its own error document. Falling
          // through here left the block on its loading shimmer for as long as the
          // page stayed open — a diagram that never arrives and never says so.
          // Every way this can fail now ends in the same place.
          throw new Error('the renderer produced markup that is not an SVG');
        }
        // A drawing carries no words a reader can hear. Announcing it as a single
        // image stops assistive technology walking its shapes one by one, and the
        // source the author wrote stays in the page as the text that says what it
        // shows — the same text a sighted reader gets when rendering fails.
        svgElement.setAttribute('role', 'img');
        const alternative = document.createElement('span');
        alternative.className = 'y-offscreen';
        alternative.textContent = source;
        alternative.id = `${id}-source`;
        // Mermaid retains an author's title and description. A drawing without
        // those words takes its name from the source already kept beside it.
        if (!svgElement.getAttribute('aria-label')?.trim() && !svgElement.getAttribute('aria-labelledby')?.trim()) {
          svgElement.setAttribute('aria-labelledby', alternative.id);
        }
        element.replaceChildren(alternative);
        element.appendChild(document.importNode(svgElement, true));
      } catch (error) {
        element.setAttribute('data-mermaid-error', '');
        console.warn('[yomihon] mermaid diagram failed to render:', error);
      }
    }
    rememberHeights(blocks);
  }

  let drawing = draw();
  preferences.onThemeChange(() => {
    retheme();
    // Drawings are chained rather than raced, so two quick changes of mind
    // leave the theme chosen last on the page; a drawing that failed does not
    // stop the one after it.
    drawing = drawing.then(draw, draw).catch((error) => {
      console.warn('[yomihon] mermaid diagram failed to redraw:', error);
    });
  });
  await drawing;
}
