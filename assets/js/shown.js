// A page the browser shows again is the page of an earlier visit. It comes back
// from the back/forward cache running where it stopped, or from the browser's
// store as the server wrote it then, and in both the reader may since have marked
// a passage, moved the bookmark or finished a note, here or in another tab. What
// a page draws of that is asked for again when it is shown.

// back is whether the reader came back to this document, and stored whether it was
// written before this visit at all: a link the pointer rested on is fetched ahead.
const [arrival] = performance.getEntriesByType('navigation');
export const back = arrival?.type === 'back_forward';
const stored = back || arrival?.deliveryType === 'navigational-prefetch';

const onRestore = (run) => addEventListener('pageshow', (event) => {
  if (event.persisted) run();
});

// whenShownAgain runs each time the page is in front of the reader again, and at
// once where the document itself is an old one.
export function whenShownAgain(run) {
  if (stored) run();
  onRestore(run);
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') run();
  });
}

// initShown asks for the desk and for a course again whole: most of what is on
// them is drawn from what was read and kept, and nothing is the reader's to lose.
// One that was fetched ahead was written a moment ago, and is not loaded twice.
export function initShown() {
  if (!document.querySelector('.y-homegrid, .y-syl')) return;
  if (back) location.reload();
  onRestore(() => location.reload());
}

let asking = null;

// pageNow is this page as the server writes it now, or null where it does not
// answer with one. What asks in the same moment is given the same page.
export function pageNow() {
  if (!asking) {
    asking = fetch(location.href, { cache: 'no-store' })
      .then(async (response) => (response.ok ? new DOMParser().parseFromString(await response.text(), 'text/html') : null))
      .catch(() => null);
    setTimeout(() => { asking = null; });
  }
  return asking;
}
