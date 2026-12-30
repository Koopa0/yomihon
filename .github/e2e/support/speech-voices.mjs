// A speech engine for a page that has none a probe could hear: the voices the
// page may choose from, and a record of what it handed over to be spoken.
const LOCAL_VOICES = [
  { name: 'Japanese device voice', lang: 'ja-JP', localService: true, default: true },
  { name: 'Traditional Chinese device voice', lang: 'zh-TW', localService: true, default: false },
  { name: 'English device voice', lang: 'en-US', localService: true, default: false },
  { name: 'French device voice', lang: 'fr-FR', localService: true, default: false },
];

export async function installSpeechVoices(page, { voices = LOCAL_VOICES } = {}) {
  await page.addInitScript((offered) => {
    const chosen = new WeakMap();
    Object.defineProperty(SpeechSynthesisUtterance.prototype, 'voice', {
      get() { return chosen.get(this) ?? null; },
      set(voice) { chosen.set(this, voice); },
    });
    const fixture = {
      voices: offered,
      // What was handed over, as it was then.
      receipts: [],
      cancels: 0,
      pending: null,
      setVoices(later) {
        this.voices = later;
        speechSynthesis.dispatchEvent(new Event('voiceschanged'));
      },
      finish(kind) {
        const utterance = this.pending;
        this.pending = null;
        utterance?.dispatchEvent(new Event(kind));
      },
      end() { this.finish('end'); },
      error() { this.finish('error'); },
    };
    window.__speechFixture = fixture;
    speechSynthesis.getVoices = () => [...fixture.voices];
    speechSynthesis.speak = (utterance) => {
      const { text, lang, rate, voice } = utterance;
      fixture.receipts.push({ text, lang, rate, voice: voice && { ...voice } });
      fixture.pending = utterance;
      // One that has already failed or been stopped does not start.
      setTimeout(() => { if (fixture.pending === utterance) utterance.dispatchEvent(new Event('start')); });
    };
    // A browser ends what it was speaking when it is told to stop.
    speechSynthesis.cancel = () => {
      fixture.cancels += 1;
      const utterance = fixture.pending;
      fixture.pending = null;
      if (utterance) setTimeout(() => utterance.dispatchEvent(new Event('end')));
    };
  }, voices);
}
