// A page the browser shows again is the page of an earlier visit. It comes back
// from the back/forward cache running where it stopped, or from the browser's
// store as the server wrote it then, and in both the reader may since have marked
// a passage, moved the bookmark or finished a note, here or in another tab. What
// a page draws of that is asked for again when it is shown.

// back is whether the reader came back to this document.
export const back = performance.getEntriesByType('navigation')[0]?.type === 'back_forward';

const onRestore = (run) => addEventListener('pageshow', (event) => {
  if (event.persisted) run();
});

// whenShownAgain runs each time the page is in front of the reader again, and at
// once where the document itself is an old one.
export function whenShownAgain(run) {
  if (back) run();
  onRestore(run);
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') run();
  });
}

// initShown asks for the desk and for a course again whole: most of what is on
// them is drawn from what was read and kept, and nothing is the reader's to lose.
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
