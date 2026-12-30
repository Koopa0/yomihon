// A page is ready to be read once its stylesheet has been applied and, where it
// returns to a kept place, the module that scrolls there has revealed the
// column. It is asked from here, because a page whose scripts are switched off
// has no timer to ask itself with.
export async function arrived(page, timeout = 3000) {
  const deadline = Date.now() + timeout;
  while (!await page.evaluate(() => document.documentElement.dataset.arrival === undefined
    && [...document.styleSheets].some((sheet) => sheet.href && new URL(sheet.href).pathname === '/static/app.css'))) {
    if (Date.now() > deadline) throw new Error(`${page.url()} did not arrive within ${timeout}ms`);
    await new Promise((resolve) => { setTimeout(resolve, 50); });
  }
}
