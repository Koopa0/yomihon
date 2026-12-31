// A reading page's one question about itself: are the words below still the
// words in the file. The server answers it from the file rather than from the
// published generation, so a reader who just saved in Obsidian is not waiting
// on a rebuild to be told anything.
//
// The page never reloads itself. It offers the reload, and only once the
// server says a reload would actually deliver the newer version — an offer
// that returns the same words twice teaches a reader to stop believing it.
// Everything here is absent without this script: the server sends no banner to
// hide, so a page with no JavaScript is a page with nothing to explain.

const POLL_MS = 5000;

// bannerBeside creates one polite status element above the article only when a
// state arrives, populating its words on a subsequent task so assistive
// technology registers the status region once without nesting live regions.
function bannerBeside(column, article) {
  let banner = null;
  let shown = '';
  let version = 0;
  const newVersion = column.dataset.freshnessNewversion;
  const reloadLabel = column.dataset.freshnessReload;
  const preparing = column.dataset.freshnessPreparing;
  const gone = column.dataset.freshnessGone;
  const searchTitleLabel = column.dataset.freshnessSearchtitle;

  function place() {
    if (banner) return { element: banner, fresh: false };
    banner = document.createElement('p');
    banner.className = 'y-freshness';
    banner.setAttribute('role', 'status');
    banner.setAttribute('aria-atomic', 'true');
    column.insertBefore(banner, article);
    return { element: banner, fresh: true };
  }

  function nextTask(run) {
    if (typeof MessageChannel === 'undefined') {
      run();
      return;
    }
    const channel = new MessageChannel();
    channel.port1.onmessage = () => run();
    channel.port2.postMessage(null);
  }

  function reloadButton() {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'y-freshness__action';
    button.textContent = reloadLabel;
    // A plain reload keeps the browser's own scroll restoration, which puts the
    // reader back at the paragraph they were reading. Assigning the same
    // address would be a fresh navigation and would lose it.
    button.addEventListener('click', () => location.reload());
    return button;
  }

  function searchLink() {
    const heading = column.querySelector('.y-article .y-title');
    const words = heading ? heading.textContent.trim() : '';
    if (!words) return null;
    const link = document.createElement('a');
    link.className = 'y-freshness__action';
    link.href = `/search?q=${encodeURIComponent(words)}`;
    link.textContent = searchTitleLabel;
    return link;
  }

  // Drawing is idempotent by state, so a banner standing for a minute neither
  // replays nor counts.
  return (state) => {
    if (state === 'unchanged') {
      version += 1;
      if (banner) {
        banner.remove();
        banner = null;
        shown = '';
      }
      return false;
    }
    if (state !== 'preparing' && state !== 'stale' && state !== 'gone') return false;
    if (state === shown) return state === 'stale' || state === 'gone';
    const { element, fresh } = place();
    const token = ++version;
    const write = () => {
      if (token !== version || !element.isConnected) return;
      element.replaceChildren();
      element.dataset.freshness = state;
      if (state === 'preparing') {
        element.append(preparing);
      } else if (state === 'stale') {
        element.append(newVersion, ' ', reloadButton());
      } else {
        element.append(gone);
        const link = searchLink();
        if (link) element.append(' ', link);
      }
    };
    if (fresh) nextTask(write);
    else write();
    shown = state;
    return state === 'stale' || state === 'gone';
  };
}

export function initFreshness() {
  const column = document.querySelector('[data-freshness-path][data-freshness-identity]');
  if (!column) return;
  const path = column.dataset.freshnessPath;
  const identity = column.dataset.freshnessIdentity;
  if (!path || !identity) return;
  // The identity of what every embed on this page came to, stamped only on a
  // page that carries an embed. The host's identity cannot cover those bytes,
  // nor their not being there, so without this half of the ask neither an edit
  // to an embedded source nor a missing one arriving reaches an open page.
  const transcluded = column.dataset.freshnessEmbeds;

  const article = column.querySelector('.y-article');
  if (!article) return;
  const present = bannerBeside(column, article);

  const segments = path.split('/').map(encodeURIComponent).join('/');
  const embedsQuery = transcluded ? `&embeds=${encodeURIComponent(transcluded)}` : '';
  const endpoint = `/freshness/${segments}?identity=${encodeURIComponent(identity)}${embedsQuery}`;
  let latched = false;
  let timer = null;
  let activeController = null;

  async function ask() {
    activeController?.abort();
    const requestController = new AbortController();
    activeController = requestController;
    try {
      const response = await fetch(endpoint, {
        headers: { Accept: 'text/plain' },
        signal: requestController.signal,
      });
      if (!response.ok) return null;
      return (await response.text()).trim();
    } catch {
      return null;
    } finally {
      if (activeController === requestController) activeController = null;
    }
  }

  function stop() {
    activeController?.abort();
    activeController = null;
    if (timer === null) return;
    clearInterval(timer);
    timer = null;
  }

  function start() {
    if (timer !== null || latched) return;
    timer = setInterval(tick, POLL_MS);
  }

  async function tick() {
    if (latched) return;
    const state = await ask();
    if (state === null || state === 'unreadable') return;
    if (latched) return;
    if (present(state)) {
      latched = true;
      stop();
    }
  }

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState !== 'visible') {
      stop();
      return;
    }
    start();
    tick();
  });
  window.addEventListener('pagehide', stop);

  if (document.visibilityState === 'visible') {
    start();
    tick();
  }
}
