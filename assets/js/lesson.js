// Use the passage language, not the interface language of its button.
function speechLanguage(passage) {
  const declared = passage?.closest?.('[lang]')?.getAttribute('lang');
  return declared || 'ja-JP';
}

// Which table cells say Japanese, and what they say. A cell is Japanese when
// its own characters declare it: kana belong to Japanese alone, so a cell
// written wholly in kana is spoken with a Japanese voice whatever language the
// article around it carries. Han characters declare nothing, because Chinese
// uses the same ones and a bare Han word would be sent to the wrong voice; they
// count only under the author's furigana, which says that the word is Japanese
// and how it is read. Everything else stays silent rather than guessed at: a
// row label that names a kana row, a note, a dash, a cell that mixes Chinese
// into the Japanese. No single voice reads both. The characters are written as
// escapes because the words a reader sees belong to the server, and the check
// that keeps them there allows no kana in a script.
const KANA = '\\u3041-\\u3096\\u309D\\u309E\\u30A1-\\u30FA\\u30FD\\u30FE\\u31F0-\\u31FF';
// What may stand between kana words without making the cell anything else: the
// prolonged-sound mark, Japanese full stops, the middle dot, a slash or arrow
// between two forms of one word, the tilde-like dash that opens a suffix (in
// both of its codepoints), and spaces.
const BETWEEN_KANA = '\\u30FC\\u3001\\u3002\\u30FB/\\uFF0F\\u2192\\u301C\\uFF5E\\s';
const WHOLLY_KANA = new RegExp(`^[${KANA}${BETWEEN_KANA}]*$`, 'u');
const ANY_KANA = new RegExp(`[${KANA}]`, 'u');
const KANA_READING = new RegExp(`^[${KANA}\\u30FC\\s]+$`, 'u');
// A bracketed tag closing a cell, such as the one that marks a katakana word,
// annotates the word and is no part of what is said. Square and round brackets,
// in their ASCII and fullwidth forms.
const CELL_NOTE = /(?:\s*(?:\[[^\]]*\]|\uFF3B[^\uFF3D]*\uFF3D|\([^)]*\)|\uFF08[^\uFF09]*\uFF09))+\s*$/u;

// A cell's text with the matching descendants left out, and a line break read
// as the space it stands for.
function cellText(cell, leaveOut) {
  const copy = cell.cloneNode(true);
  copy.querySelectorAll(leaveOut).forEach((node) => {
    node.remove();
  });
  copy.querySelectorAll('br').forEach((lineBreak) => {
    lineBreak.replaceWith(' ');
  });
  return copy.textContent.normalize('NFC').replace(CELL_NOTE, '').trim();
}

// A reading that vouches for its base text: kana, and at least one of them. A
// reading of spaces alone says nothing about how the base is read.
function isKanaReading(reading) {
  const text = reading.textContent.normalize('NFC');
  return KANA_READING.test(text) && ANY_KANA.test(text);
}

// What a Japanese cell says, or '' for a cell that is not one. The base text
// under furigana is spoken, as in a marked paragraph, and the furigana is only
// the evidence. A pause stands where an author wrote a slash or an arrow, and
// the dash before a suffix is not spoken at all.
function japaneseCellSpeech(cell) {
  const readings = [...cell.querySelectorAll('rt')];
  if (!readings.every(isKanaReading)) return '';
  // A ruby with no reading at all leaves its base text unvouched for, and an
  // empty list of readings would pass the check above.
  if (![...cell.querySelectorAll('ruby')].every((ruby) => ruby.querySelector('rt'))) return '';
  const spoken = cellText(cell, 'rt, rp');
  if (!WHOLLY_KANA.test(cellText(cell, 'ruby'))) return '';
  if (readings.length === 0 && !ANY_KANA.test(spoken)) return '';
  return spoken
    .replace(/\s*[/\uFF0F\u2192]\s*/gu, '\u3001')
    .replace(/[\u301C\uFF5E]/gu, '')
    .replace(/\s+/gu, ' ')
    .trim();
}

export function initLesson(enhanceCodeCopy) {
  let speechRate = 0.8;
  let speechGeneration = 0;
  // What the voice has been given, and the button it was asked for from.
  let reading = null;
  let voiceReadiness = null;

  // A device with no voices may never announce voiceschanged. Bound the wait
  // so its reader can hear the refusal instead of keeping a pending control.
  function voicesReady() {
    voiceReadiness ??= speechSynthesis.getVoices().length
      ? Promise.resolve()
      : new Promise((resolve) => {
        const finish = () => {
          speechSynthesis.removeEventListener('voiceschanged', finish);
          clearTimeout(deadline);
          resolve();
        };
        const deadline = setTimeout(finish, 1000);
        speechSynthesis.addEventListener('voiceschanged', finish, { once: true });
      });
    return voiceReadiness;
  }

  // Likely subtags let a region's voice match the passage's language and
  // script, while accepting the underscore spelling devices also report.
  function speechLocale(tag) {
    try {
      const locale = new Intl.Locale(tag.replaceAll('_', '-'));
      return locale.language === 'und' ? locale : locale.maximize();
    } catch {
      return null;
    }
  }

  // Other voices may send the passage off the machine. Only voices the
  // browser reports as local are eligible for an explicit speech handoff.
  function localVoice(tag) {
    const voices = speechSynthesis.getVoices().filter((voice) => voice.localService === true);
    const requested = speechLocale(tag);
    if (!requested) return null;
    if (requested.language === 'und') return voices.find((voice) => voice.default && speechLocale(voice.lang)) ?? null;
    let selected = null;
    let bestRank = -1;
    for (const voice of voices) {
      const candidate = speechLocale(voice.lang);
      if (!candidate || !(candidate.language === requested.language && candidate.script === requested.script)) continue;
      const rank = (candidate.region === requested.region ? 2 : 0) + (voice.default ? 1 : 0);
      if (rank > bestRank) {
        selected = voice;
        bestRank = rank;
      }
    }
    return selected;
  }
  const column = document.querySelector('[data-readaloud-controls]');
  const rateTemplate = column?.dataset.readaloudRate ?? '';
  const stopThisLabel = column?.dataset.readaloudStopthis ?? '';
  const stoppedLabel = column?.dataset.readaloudStopped ?? '';
  const playingLabel = column?.dataset.readaloudPlaying ?? '';
  const finishedLabel = column?.dataset.readaloudFinished ?? '';
  const noVoiceLabel = column?.dataset.readaloudNovoice ?? '';
  const unavailableLabel = column?.dataset.readaloudUnavailable ?? '';
  const progressTemplate = column?.dataset.readaloudProgress ?? '';
  const cellTemplate = column?.dataset.readaloudCell ?? '';

  // Reading a note through: every marked paragraph in document order, the
  // cursor on the one the voice last took, and whether the walk is still live.
  // The cursor outlives the walk, so previous and next carry on from wherever
  // the reader was left rather than from the top of the note.
  let readingButtons = [];
  let cursor = -1;
  let running = false;
  let repeating = false;
  let readingMark = null;
  const toolbar = column?.querySelector('.y-ttsbar');
  const playAllButton = toolbar?.querySelector('[data-readaloud-play]');
  const previousButton = toolbar?.querySelector('.y-ttsbar__prev');
  const repeatButton = toolbar?.querySelector('[data-readaloud-repeat]');
  const nextButton = toolbar?.querySelector('.y-ttsbar__next');
  const stopButton = toolbar?.querySelector('.y-ttsbar__stop');
  const collapseButton = toolbar?.querySelector('[data-readaloud-collapse]');
  const speechFaultClose = toolbar?.querySelector('[data-speech-fault-close]');
  let speechStatus = toolbar?.querySelector('.y-ttsbar__status');

  function syncPlayerHeight() {
    if (!toolbar) return;
    const sticky = toolbar.hasAttribute('data-running') || toolbar.hasAttribute('data-tts-fault');
    document.documentElement.style.setProperty('--player-height', sticky ? `${toolbar.offsetHeight}px` : '0px');
  }

  function expandPlayer() {
    if (!toolbar) return;
    toolbar.dataset.ttsState = 'active';
    syncPlayerHeight();
  }

  function clearFault() {
    if (speechFaultClose) speechFaultClose.hidden = true;
    toolbar?.removeAttribute('data-tts-fault');
    syncPlayerHeight();
  }

  speechFaultClose?.addEventListener('click', () => {
    clearFault();
    if (speechStatus && (speechStatus.textContent === noVoiceLabel || speechStatus.textContent === unavailableLabel)) {
      speechStatus.textContent = '';
    }
    playAllButton?.focus({ preventScroll: true });
  });

  // The paragraph the voice is on, which the stylesheet colours. It is state
  // about a moment rather than a fact about the note, so no server can know it
  // and the page is never served carrying one.
  function markReading(wrapper) {
    if (readingMark === wrapper) return;
    readingMark?.removeAttribute('data-reading');
    readingMark = wrapper ?? null;
    readingMark?.setAttribute('data-reading', '');
  }

  // Giving the walk up. The cursor stays where it is: a reader who stops and
  // then asks for the next paragraph means the one after what they just heard.
  function endRun() {
    running = false;
    refreshRunControls();
  }

  function refreshRunControls() {
    playAllButton?.setAttribute('aria-pressed', String(running));
    repeatButton?.setAttribute('aria-pressed', String(repeating));
    toolbar?.toggleAttribute('data-running', running);
    // Refused at the ends rather than wrapping: a note read in order has a
    // first paragraph with nothing before it and a last with nothing after.
    setStep(previousButton, cursor <= 0);
    setStep(nextButton, cursor >= readingButtons.length - 1);
    setStep(stopButton, !running && !reading);
    syncPlayerHeight();
  }

  // A disabled step loses focus. Keep keyboard navigation in the player.
  function setStep(button, off) {
    if (!button) return;
    if (off && document.activeElement === button) playAllButton?.focus({ preventScroll: true });
    button.disabled = off;
  }

  function announceProgress(index) {
    announce(progressTemplate
      .replace('{n}', String(index + 1))
      .replace('{total}', String(readingButtons.length)));
  }

  function resetSpeakButton() {
    if (!reading) return;
    const button = reading.trigger;
    button.removeAttribute('data-speaking');
    // The server labelled this button; putting its own label back is one
    // fewer copy of the same sentence than carrying a second one here.
    if (button.dataset.readaloudIdle) button.setAttribute('aria-label', button.dataset.readaloudIdle);
    // The colour stands for the voice this button started, so the two are let
    // go in the same breath. Left behind, it points at a paragraph nothing is
    // reading and the reader follows it.
    markReading(null);
    reading = null;
    refreshRunControls();
  }

  function announce(text) {
    if (!speechStatus || !text) return;
    if (text !== unavailableLabel && text !== noVoiceLabel) {
      clearFault();
      speechStatus.textContent = text;
      return;
    }
    speechStatus.textContent = text;
    if (toolbar) {
      // Collapse unusable transport controls so a missing voice never leaves
      // disabled buttons or contradictory active indicators above the text.
      toolbar.dataset.ttsState = 'idle';
      toolbar.setAttribute('data-tts-fault', '');
      if (speechFaultClose) speechFaultClose.hidden = false;
      syncPlayerHeight();
      return;
    }
    // Practice-only pages have no toolbar: show a compact fault notice.
    const message = document.createElement('span');
    message.textContent = text;
    message.className = 'y-speech-fault';
    speechStatus.replaceChildren(message);
    setTimeout(() => message.remove(), 8000);
  }

  // Silent cancellation used when replacing one utterance with another (next,
  // speed change, or single-sentence repeat) so screen readers do not hear a
  // spurious "Stopped" before the next utterance begins.
  function cancelSpeech() {
    if (!('speechSynthesis' in window)) return;
    speechGeneration += 1;
    speechSynthesis.cancel();
    resetSpeakButton();
  }

  function stopSpeech() {
    if (!('speechSynthesis' in window)) return;
    cancelSpeech();
    announce(stoppedLabel);
  }

  // fromBar says the bar asked for this paragraph — the walk's own advance, or
  // a press on play through, previous or next. Every other press is a reader
  // asking for one paragraph and not for the ones after it, so it gives the
  // walk up and hears the voice announce itself; the bar has already said which
  // paragraph this is, and the voice starting is not news on top of that. The
  // giving up is the default, so a speaker added later has to say it belongs to
  // the walk before it can keep one alive.
  async function speakText(text, trigger = null, passage = trigger?.parentElement, fromBar = false) {
    if (!text || !('speechSynthesis' in window)) return;
    clearFault();
    expandPlayer();
    if (!fromBar) {
      repeating = false;
      endRun();
      if (trigger && trigger === reading?.trigger) {
        stopSpeech();
        return;
      }
    }
    cancelSpeech();
    const generation = speechGeneration;
    const utterance = new SpeechSynthesisUtterance(text);
    // Each passage owns its speech language independently of article language
    // and the interface language on its control.
    utterance.lang = speechLanguage(passage);
    utterance.rate = speechRate;
    if (trigger) {
      reading = { text, trigger, passage };
      trigger.setAttribute('data-speaking', '');
      trigger.dataset.readaloudIdle ??= trigger.getAttribute('aria-label') ?? '';
      if (stopThisLabel) trigger.setAttribute('aria-label', stopThisLabel);
      markReading(trigger.closest('.y-reading'));
      refreshRunControls();
    }
    // The walk writes its progress while this yields. A missing voice then
    // ends the walk and says why once, after that progress sentence.
    await voicesReady();
    if (generation !== speechGeneration) return;
    const unavailable = (message) => {
      if (generation !== speechGeneration) return;
      repeating = false;
      endRun();
      announce(message);
      resetSpeakButton();
    };
    const voice = localVoice(utterance.lang);
    if (!voice) {
      unavailable(noVoiceLabel);
      return;
    }
    utterance.voice = voice;
    utterance.addEventListener('start', () => {
      if (generation === speechGeneration) {
        refreshRunControls();
        if (!fromBar) announce(playingLabel);
      }
    }, { once: true });
    utterance.addEventListener('end', () => {
      if (generation !== speechGeneration) return;
      if (repeating) {
        speakText(text, trigger, passage, true);
        return;
      }
      if (running) {
        advance();
        return;
      }
      announce(finishedLabel);
      resetSpeakButton();
    }, { once: true });
    utterance.addEventListener('error', () => unavailable(unavailableLabel), { once: true });
    speechSynthesis.speak(utterance);
  }

  // One paragraph of the walk. Whether the walk goes on afterwards is the
  // caller's to say: an advance and play through keep it, previous and next
  // keep whatever the reader already had, and a press on a paragraph's own
  // speaker never comes through here at all.
  function speakAt(index, keepRunning) {
    const button = readingButtons[index];
    if (!button) return;
    cursor = index;
    running = keepRunning;
    // The passage is left to the default — the element enclosing this
    // paragraph's own speaker — so a note read through resolves the voice once
    // for each paragraph rather than once for the note.
    speakText(button.getAttribute('data-tts'), button, undefined, true);
    announceProgress(index);
    refreshRunControls();
  }

  const inSight = (element) => {
    const { top, bottom } = element.getBoundingClientRect();
    return bottom > 0 && top < innerHeight;
  };

  // The sticky player wraps differently across languages and text sizes.
  function follow(button) {
    const passage = button.closest('.y-reading') ?? button;
    const { top, bottom } = passage.getBoundingClientRect();
    const bar = running ? toolbar.offsetHeight : 0;
    const clearance = bar + parseFloat(getComputedStyle(passage).scrollMarginTop);
    if (top >= clearance - 1 && bottom <= innerHeight) return;
    // scrollIntoView also moves the appropriate pane of a comparison.
    passage.style.scrollMarginTop = `${clearance}px`;
    // A smooth scroll can finish after a skip and hide the new line behind the player.
    passage.scrollIntoView({ behavior: 'instant' });
    passage.style.removeProperty('scroll-margin-top');
  }

  // The walk moves on when an utterance ends of its own accord. The page goes
  // with it unless the reader has gone to look at something else.
  function advance() {
    if (cursor + 1 >= readingButtons.length) {
      endRun();
      announce(finishedLabel);
      resetSpeakButton();
      return;
    }
    const beside = inSight(readingButtons[cursor].closest('.y-reading') ?? readingButtons[cursor]);
    speakAt(cursor + 1, true);
    if (beside) follow(readingButtons[cursor]);
  }

  // Previous and next move the reader whether a walk is live or not: mid-walk
  // they skip and the walk carries on from the new paragraph, at rest they read
  // one paragraph and stop there. Either way the same sentence says where the
  // reader now is, so skipping and advancing sound alike.
  function step(delta) {
    const target = cursor + delta;
    if (target < 0 || target >= readingButtons.length) return;
    speakAt(target, running);
    follow(readingButtons[target]);
  }

  function initTextToSpeech() {
    if (!column) return;
    if (!('speechSynthesis' in window)) {
      const readings = toolbar?.querySelector('[data-ruby-toggle]');
      if (readings) toolbar.replaceWith(readings);
      else toolbar?.remove();
      return;
    }
    if (!toolbar) {
      // A practice card can speak even when the article has no player.
      speechStatus = document.createElement('span');
      speechStatus.className = 'y-ttsbar__status';
      speechStatus.setAttribute('aria-live', 'polite');
      speechStatus.lang = document.documentElement.lang;
      column.append(speechStatus);
    }
    // A voice can outlive its page.
    window.addEventListener('pagehide', () => {
      repeating = false;
      endRun();
      speechGeneration += 1;
      speechSynthesis.cancel();
    });
    if (!toolbar) return;
    toolbar.inert = false;
    // A sticky player can wrap again after a resize or a text-size change.
    // Reserve its actual height for scroll-padding and top replies while active.
    new ResizeObserver(syncPlayerHeight).observe(toolbar);
    readingButtons = [...column.querySelectorAll('[data-tts]')];
    playAllButton.addEventListener('click', () => {
      repeating = false;
      if (running) {
        endRun();
        stopSpeech();
        return;
      }
      // Play through picks the reader up where they are: the paragraph the
      // voice last took, or the first when they have not started yet or are
      // standing on the last one with nothing after it.
      speakAt(cursor >= 0 && cursor < readingButtons.length - 1 ? cursor : 0, true);
      follow(readingButtons[cursor]);
    });
    previousButton.addEventListener('click', () => step(-1));
    repeatButton?.addEventListener('click', () => {
      repeating = !repeating;
      refreshRunControls();
      if (repeating && !reading && readingButtons.length > 0) {
        const at = cursor >= 0 && cursor < readingButtons.length ? cursor : 0;
        speakAt(at, false);
        follow(readingButtons[at]);
      }
    });
    nextButton.addEventListener('click', () => step(1));
    stopButton?.addEventListener('click', () => {
      repeating = false;
      endRun();
      stopSpeech();
    });
    collapseButton?.addEventListener('click', () => {
      repeating = false;
      if (running || reading) {
        endRun();
        stopSpeech();
      }
      clearFault();
      if (speechStatus) speechStatus.textContent = '';
      toolbar.dataset.ttsState = 'idle';
      playAllButton?.focus({ preventScroll: true });
    });
    const rates = toolbar.querySelectorAll('[data-speech-rate]');
    rates.forEach((rateButton) => {
      const rate = Number(rateButton.dataset.speechRate);
      if (rateButton.getAttribute('aria-pressed') === 'true') speechRate = rate;
      rateButton.addEventListener('click', () => {
        speechRate = rate;
        rates.forEach((candidate) => {
          candidate.setAttribute('aria-pressed', String(candidate === rateButton));
        });
        // An utterance keeps the speed it was started at, so what is being read
        // is started again, and whether the walk goes on is left as it was.
        if (reading) speakText(reading.text, reading.trigger, reading.passage, true);
        announce(rateTemplate.replace('{rate}', String(rate)));
      });
    });
    refreshRunControls();

    readingButtons.forEach((button) => {
      button.addEventListener('click', () => {
        // The cursor follows a reader who presses a paragraph's own speaker, so
        // next afterwards means the paragraph after that one.
        cursor = readingButtons.indexOf(button);
        speakText(button.getAttribute('data-tts'), button);
        refreshRunControls();
      });
    });
  }

  // A speaker beside each table cell that says Japanese. It is the same speech
  // owner as the marked paragraphs, so voice choice, speed, stopping on a second
  // press and the unavailable message are theirs rather than a second copy. The
  // buttons carry no data-tts, which keeps them out of the walk through the
  // marked paragraphs: a table is something to dip into, not something to be
  // read through. A page offers them only where it already offers speech, since
  // that is where its words and its status line arrive.
  function initCellSpeech() {
    if (!cellTemplate || !('speechSynthesis' in window)) return;
    // The cell has no way to declare its own language, and the article around it
    // may be tagged Chinese or not at all, so the voice is asked for through a
    // passage that is Japanese by construction.
    const japanese = document.createElement('span');
    japanese.lang = 'ja';
    column.querySelectorAll('.y-prose td').forEach((cell) => {
      const spoken = japaneseCellSpeech(cell);
      if (!spoken) return;
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'y-cellspeak';
      // The label is interface language wrapped around authored words, so it is
      // declared in the interface's language and the words ride inside it.
      button.lang = document.documentElement.lang;
      button.setAttribute('aria-label', cellTemplate.replace('{text}', spoken));
      button.addEventListener('click', () => speakText(spoken, button, japanese));
      cell.append(button);
    });
    // A speaker hangs past the end of its words. Between columns the next cell's
    // padding takes the hang; the last column has none, and the wrapper around
    // a table clips or scrolls what passes its edge. Only a table that cannot
    // hold its speakers is given room for them, so a table that can is laid out
    // exactly as it was. The measure is repeated when the window changes size
    // and when the page's fonts arrive, since both change how wide the words are.
    const wraps = new Set([...column.querySelectorAll('.y-cellspeak')]
      .map((button) => button.closest('.y-tablewrap')).filter(Boolean));
    let pendingRoom = 0;
    function makeRoom() {
      wraps.forEach((wrap) => {
        wrap.classList.remove('y-tablewrap--room');
      });
      [...wraps]
        .filter((wrap) => wrap.scrollWidth > wrap.clientWidth)
        .forEach((wrap) => {
          wrap.classList.add('y-tablewrap--room');
        });
    }
    makeRoom();
    document.fonts?.ready.then(makeRoom);
    window.addEventListener('resize', () => {
      cancelAnimationFrame(pendingRoom);
      pendingRoom = requestAnimationFrame(makeRoom);
    });
  }

  function initSlotCard(card) {
    const dataElement = card.querySelector('script.y-slotdata');
    if (!dataElement) return;
    let data;
    try {
      data = JSON.parse(dataElement.textContent);
    } catch {
      return;
    }
    const keys = data.keys || [];
    const selection = {};
    keys.forEach((key) => { selection[key] = 0; });
    const fill = (key) => {
      const slot = data.slots[key];
      if (!slot || !slot.fills.length) return null;
      return slot.fills[selection[key]] || slot.fills[0];
    };
    function render() {
      keys.forEach((key) => {
        const value = fill(key);
        if (!value) return;
        card.querySelectorAll(`.y-slotout[data-slot-key="${key}"]`).forEach((output) => {
          const base = output.querySelector('ruby > span');
          const reading = output.querySelector('rt');
          if (base) base.textContent = value.jp;
          if (reading) reading.textContent = value.reading;
        });
      });
      const gloss = card.querySelector('.y-slotgloss');
      if (gloss) {
        gloss.textContent = data.gloss.replace(/\{([A-Za-z0-9]+)\}/g, (_, key) => {
          const value = fill(key);
          return value ? value.zh : `{${key}}`;
        });
      }
    }
    // Shuffle moves every slot at once and writes the new choice straight into
    // each select, which is an assignment and so reports nothing: the sentence
    // and the gloss both change with no sound at all. This says what the card
    // now reads. It is built from the same data the sentence is built from, and
    // takes the gloss off the card after it has been rewritten, so the two can
    // never drift apart. The gloss is marked Traditional Chinese because the
    // region around it is Japanese.
    const live = card.querySelector('.y-slotlive');
    function announce() {
      if (!live) return;
      const sentence = document.createElement('span');
      sentence.textContent = data.template.replace(/\{([A-Za-z0-9]+)\}/g, (_, key) => fill(key)?.jp || '');
      const gloss = document.createElement('span');
      gloss.lang = 'zh-Hant';
      gloss.textContent = card.querySelector('.y-slotgloss')?.textContent || '';
      live.replaceChildren(sentence, ' ', gloss);
    }
    // Picking from a select is left alone: the select speaks the option itself,
    // and repeating the whole sentence over it would talk across that.
    card.querySelectorAll('select[data-slot-key]').forEach((select) => {
      select.addEventListener('change', () => {
        selection[select.getAttribute('data-slot-key')] = Number(select.value) || 0;
        quiet();
        render();
      });
    });
    const speakButton = card.querySelector('[data-slot-action="speak"]');
    // Handing the button over is what makes this the same control the reader
    // already met further up the page: pressing it while it speaks stops,
    // instead of cancelling and starting the same sentence over again, and it
    // carries the speaking state and the stop label while it runs.
    speakButton?.addEventListener('click', () => {
      speakText(
        data.template.replace(/\{([A-Za-z0-9]+)\}/g, (_, key) => fill(key)?.jp || ''),
        speakButton,
        card.querySelector('.y-slotoutput'),
      );
    });
    // A sentence that is changed is no longer the one being spoken, and the next
    // press of the speaker is for the new one.
    function quiet() {
      if (reading && reading.trigger === speakButton) stopSpeech();
    }
    card.querySelector('[data-slot-action="shuffle"]')?.addEventListener('click', () => {
      quiet();
      keys.forEach((key) => {
        const count = data.slots[key]?.fills.length || 0;
        if (!count) return;
        selection[key] = Math.floor(Math.random() * count);
        const select = card.querySelector(`select[data-slot-key="${key}"]`);
        if (select) select.value = String(selection[key]);
      });
      render();
      announce();
    });
  }

  // The section a link names, if it names one. A link that carries no fragment,
  // or one this browser cannot decode, names the note itself.
  function fragmentOf(href) {
    const hash = (href || '').split('#')[1];
    if (!hash) return '';
    try {
      return decodeURIComponent(hash);
    } catch {
      return hash;
    }
  }

  function initConceptSheet() {
    const dialog = document.querySelector('[data-concept-sheet]');
    if (!dialog) return;
    if (!('commandForElement' in HTMLButtonElement.prototype)) {
      dialog.querySelector('[command="close"]')?.addEventListener('click', () => dialog.close());
    }
    const title = dialog.querySelector('[data-concept-title]');
    const body = dialog.querySelector('[data-concept-body]');
    document.addEventListener('click', (event) => {
      const trigger = event.target.closest('[data-concept]');
      if (trigger) {
        const template = document.getElementById(`_y-concept-${trigger.getAttribute('data-concept')}`);
        if (!template) return;
        event.preventDefault();
        title.textContent = template.dataset.title || '';
        body.replaceChildren(template.content.cloneNode(true));
        enhanceCodeCopy(body);
        // The markup cannot declare this one. The trigger is a link the
        // renderer wrote into the note's prose, and the attributes naming an
        // act belong to buttons — a button here would take away the plain
        // navigation to the concept note that a reader with no script relies
        // on. And the words in the sheet arrive on the line above, so a sheet
        // the browser opened by itself would be an empty one.
        if (!dialog.open) dialog.showModal();
        // A link may name one section of the note rather than the note. The
        // sheet is its own scrolling box, so the jump a page makes to an id
        // cannot reach inside it, and a reader who asked for a section arrived
        // at the top of the note with no sign of where they had asked to be.
        // Measured after the sheet is shown, because a closed one has no
        // layout to measure.
        const section = fragmentOf(trigger.getAttribute('href'));
        const target = section ? body.querySelector(`#${CSS.escape(section)}`) : null;
        body.scrollTop = target
          ? target.getBoundingClientRect().top - body.getBoundingClientRect().top + body.scrollTop
          : 0;
      }
    });
  }

  initTextToSpeech();
  initCellSpeech();
  document.querySelectorAll('.y-slotcard').forEach(initSlotCard);
  initConceptSheet();
}
