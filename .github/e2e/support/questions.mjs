// The questions about whole places that the server keeps, as a probe asks after
// them from outside a page: the marks page says which marks there are, and each
// is asked for by its id.
import { baseUrl as BASE } from './base.mjs';

async function answered(method, address, body) {
  const response = await fetch(BASE + address, {
    method,
    ...(body ? { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) } : {}),
  });
  if (!response.ok) throw new Error(`BROKEN: ${method} ${address} answered ${response.status}: ${await response.text()}`);
  return response;
}

export async function openQuestions() {
  const shelf = await (await answered('GET', '/marks')).text();
  const marks = [];
  for (const [, id] of shelf.matchAll(/ data-mark-row="([0-9a-f]+)"/g)) marks.push(await (await answered('GET', `/mark/${id}`)).json());
  return marks.filter((mark) => mark.kind === 'question' && !mark.quote && (mark.resolved ?? '0001').startsWith('0001'));
}

export const askAbout = async (path, anchor = '', body = '') => (await answered('POST', '/mark', { kind: 'question', path, anchor, body })).json();

// takeAway removes the open questions that which says are the probe's own.
export async function takeAway(which) {
  for (const mark of await openQuestions()) {
    if (which(mark)) await answered('DELETE', `/mark/${mark.id}`, { seen: mark.seen });
  }
}
