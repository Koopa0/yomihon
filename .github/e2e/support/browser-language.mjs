// Pins the language every probe's browser asks in, since the server answers a
// reader who chose none in it: a probe says the same thing on every machine.
// probes.sh loads this ahead of each probe. A context that names its own locale
// keeps it.
import { chromium } from 'playwright-core';

const defaultLocale = 'zh-TW';

const launch = chromium.launch.bind(chromium);
chromium.launch = async (...args) => {
  const browser = await launch(...args);
  const newContext = browser.newContext.bind(browser);
  const newPage = browser.newPage.bind(browser);
  browser.newContext = (options = {}) => newContext({ locale: defaultLocale, ...options });
  browser.newPage = (options = {}) => newPage({ locale: defaultLocale, ...options });
  return browser;
};
