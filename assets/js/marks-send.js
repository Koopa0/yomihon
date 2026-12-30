// What the pages that show the reader's marks ask of the server, and how the text
// it answers reaches the clipboard.

// send is one request, and what the page needs to know of its answer.
export async function send(method, url, body, { keepalive = false } = {}) {
  const response = await fetch(url, {
    method,
    keepalive,
    cache: 'no-store',
    headers: { Accept: 'application/json', ...(body ? { 'Content-Type': 'application/json' } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  });
  let json = null;
  try {
    json = await response.clone().json();
  } catch {
    // A refusal is plain words, which are not for the page to show.
  }
  return { status: response.status, json };
}

// plain is words as they are compared: a page's text has one kind of line end.
export const plain = (words) => (words ?? '').replace(/\r\n?/g, '\n');

// refused is what the page keeps of an answer that did not do what was asked.
export const refused = (answer) => ({ ok: false, status: answer.status, reason: answer.json?.reason });

// reasonOf says why, in the page's own words: nothing answered, there is no room
// for another mark, or the folder the marks are kept in did not take it.
export function reasonOf(strings, { status, reason }) {
  if (status === 0) return strings.reasonNoAnswer;
  return reason === 'limit' ? strings.reasonLimit : strings.reasonNotWrite;
}

// copyFrom puts the text the server writes out for a mark, a list or a passage on
// the clipboard, and says whether it got there. A browser lets a page write only
// in answer to a press, so the clipboard is handed the promise at once and the
// text follows it; one that takes no promise is handed the text when it is here.
export async function copyFrom(url, body) {
  const text = fetch(url, {
    method: body ? 'POST' : 'GET',
    cache: 'no-store',
    headers: body ? { 'Content-Type': 'application/json' } : {},
    body: body ? JSON.stringify(body) : undefined,
  }).then((response) => {
    if (!response.ok) throw new Error(`copy answered ${response.status}`);
    return response.text();
  });
  try {
    if (window.ClipboardItem && navigator.clipboard?.write) {
      await navigator.clipboard.write([new ClipboardItem({ 'text/plain': text.then((t) => new Blob([t], { type: 'text/plain' })) })]);
    } else {
      await navigator.clipboard.writeText(await text);
    }
    return true;
  } catch {
    text.catch(() => {});
    return false;
  }
}
