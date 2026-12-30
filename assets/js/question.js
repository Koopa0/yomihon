// The buttons that mark a whole place as a question: beside a heading, on a drill
// card, and in the sheet a concept is opened in. A button is a question made or
// taken away and nothing else, so one with words in it is never taken away by it.
//
// A page that draws the reader's marks shows the question itself beside the
// place and keeps the button in step (marks.js). The columns of two notes read
// side by side, and a concept, which is another note's text, draw none: there
// the button asks the server what the question is and says what it did beside
// itself.
import { lapse } from './mark.js';
import { send } from './marks-send.js';
import { pageNow, whenShownAgain } from './shown.js';

const today = () => {
  const now = new Date();
  const two = (n) => String(n).padStart(2, '0');
  return `${now.getFullYear()}-${two(now.getMonth() + 1)}-${two(now.getDate())}`;
};

export function initQuestion(marks) {
  const articles = [...document.querySelectorAll('[data-question-endpoint]')];
  if (articles.length === 0) return;
  const endpoint = articles[0].dataset.questionEndpoint;
  const keyOf = (path, anchor) => JSON.stringify([path, anchor]);
  // The questions known of each place, which may have been taken away or answered
  // since: what they are now is always asked for.
  const asked = new Map();
  const known = (key, id) => asked.set(key, (asked.get(key) ?? new Set()).add(id));
  const learn = (page) => {
    for (const article of page.querySelectorAll('[data-question-endpoint]')) {
      for (const { path, anchor, id } of JSON.parse(article.dataset.questionAsked)) known(keyOf(path, anchor), id);
    }
  };
  learn(document);
  // Each button this page draws no mark at, to be set again when it is shown again.
  const bound = [];

  // questionAt is the open question of a place, null where it has none. Two
  // computers may each have marked it, so there can be more than one.
  async function questionAt(key) {
    for (const id of asked.get(key) ?? []) {
      const { status, json } = await send('GET', `${endpoint}/${id}`);
      if (status === 404) continue;
      if (status !== 200) throw new Error(`the question answered ${status}`);
      if (!json.deleted && json.kind === 'question' && (json.resolved ?? '0001').startsWith('0001')) return json;
    }
    return null;
  }

  // press makes the question of a place, or takes away one that says nothing. It
  // answers whether the place has one now, and which words say what was done.
  async function press(article, path, anchor) {
    const key = keyOf(path, anchor);
    const there = await questionAt(key);
    if (there?.body) return { open: true, said: article.dataset.questionWritten };
    const answer = there
      ? await send('DELETE', `${endpoint}/${there.id}`, { seen: there.seen })
      : await send('POST', endpoint, { kind: 'question', path, anchor });
    if (answer.status !== 200 && answer.status !== 201) throw new Error(`the change answered ${answer.status}`);
    known(key, answer.json.id);
    marks?.noted?.(answer.json, there);
    if (!there) return { open: true, said: article.dataset.questionSaved };
    return { open: Boolean(await questionAt(key)), said: article.dataset.questionCleared };
  }

  // bind makes a button of a place this page draws no mark at.
  function bind(article, button, path, anchor, { say, reflect }) {
    const show = (open) => {
      button.setAttribute('aria-pressed', String(open));
      reflect?.(open);
    };
    button.addEventListener('click', async () => {
      if (button.getAttribute('aria-disabled') === 'true') return;
      button.setAttribute('aria-disabled', 'true');
      try {
        const { open, said } = await press(article, path, anchor);
        show(open);
        say(said);
      } catch {
        say(article.dataset.questionFailed);
      } finally {
        button.removeAttribute('aria-disabled');
      }
    });
    button.disabled = false;
    bound.push({ key: keyOf(path, anchor), button, show });
    return show;
  }

  function build(container, article) {
    const group = document.createElement('div');
    group.dataset.questionControl = '';
    group.lang = article.dataset.questionLang;
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'y-xbtn';
    button.textContent = article.dataset.questionLabel;
    button.disabled = true;
    button.setAttribute('aria-pressed', 'false');
    const said = document.createElement('p');
    said.className = 'y-question__said';
    said.setAttribute('role', 'status');
    group.append(button, said);
    container.append(group);
    return { button, say: (words) => { said.textContent = words; } };
  }

  for (const article of articles) {
    const path = article.dataset.questionPath;
    const prefix = article.dataset.questionPrefix;
    for (const button of article.querySelectorAll('[data-section-mark]')) {
      const anchor = button.dataset.sectionAnchor;
      if (marks?.place) {
        marks.place(anchor, button);
        continue;
      }
      const margin = button.closest('[data-section-margin]');
      const said = margin.querySelector('[data-section-said]');
      const date = margin.querySelector('[data-section-date]');
      bind(article, button, path, anchor, {
        say: (words) => {
          said.textContent = words;
          lapse(said);
        },
        reflect: (open) => {
          date.hidden = !open;
          if (open && !date.getAttribute('datetime')) date.dateTime = today();
        },
      });
    }
    for (const card of article.querySelectorAll('.y-slotcard')) {
      const heading = card.querySelector('.y-slotcard__abstract[id]');
      if (!heading) continue;
      const anchor = heading.id.slice(prefix.length);
      const { button, say } = build(card, article);
      if (marks?.place) marks.place(anchor, button);
      else bind(article, button, path, anchor, { say })(asked.has(keyOf(path, anchor)));
    }
  }

  whenShownAgain(async () => {
    const now = await pageNow();
    if (now) learn(now);
    for (const { key, button, show } of bound) {
      if (button.isConnected) questionAt(key).then((there) => show(Boolean(there)), () => {});
    }
  });

  // lesson.js has already opened and filled this native dialog from the link.
  document.addEventListener('click', (event) => {
    const trigger = event.target.closest('[data-concept]');
    const article = trigger?.closest('[data-question-endpoint]');
    const dialog = document.querySelector('[data-concept-sheet]');
    const body = dialog?.querySelector('[data-concept-body]');
    if (!article || !dialog?.open || !body) return;
    dialog.querySelector('[data-question-control]')?.remove();
    const address = new URL(trigger.href, location.href);
    if (address.origin !== location.origin || !address.pathname.startsWith('/notes/')) return;
    let path;
    let anchor;
    try {
      path = decodeURIComponent(address.pathname.slice('/notes/'.length));
      anchor = decodeURIComponent(address.hash.slice(1));
    } catch {
      // A malformed address remains a link, never a guessed mark location.
      return;
    }
    const { button, say } = build(body, article);
    const show = bind(article, button, path, anchor, { say });
    // A question of this place may have been taken back since the page came.
    questionAt(keyOf(path, anchor)).then((there) => show(Boolean(there)), () => say(article.dataset.questionFailed));
  });
}
