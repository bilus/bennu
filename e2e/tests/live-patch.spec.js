const { test, expect } = require('Bennu-e2e/test-fixtures');
const { syncLV } = require('Bennu-e2e/utils');

const url = (path) => new RegExp(path.replace(/[?]/g, '\\?') + '$');

// openPager opens page 1 and counts to 1, which a new start would reset.
const openPager = async (page) => {
  await page.goto('/pager?page=1');
  await syncLV(page);
  await page.click('#pager button');
  await expect(page.locator('#pager .count')).toHaveText('1');
};

test('live patch: a link changes the page and the address bar and keeps the state', async ({ page }) => {
  await openPager(page);
  await page.click('#second');
  await expect(page.locator('#pager .page')).toHaveText('page 2');
  await expect(page).toHaveURL(url('/pager?page=2'));
  await expect(page.locator('#pager .count')).toHaveText('1');
});

test('live patch: Back and Forward patch too', async ({ page }) => {
  await openPager(page);
  await page.click('#second');
  await expect(page.locator('#pager .page')).toHaveText('page 2');
  await page.goBack();
  await expect(page.locator('#pager .page')).toHaveText('page 1');
  await page.goForward();
  await expect(page.locator('#pager .page')).toHaveText('page 2');
  await expect(page.locator('#pager .count')).toHaveText('1');
});

test('live patch: the link state "replace" adds no history entry', async ({ page }) => {
  await openPager(page);
  await page.click('#second');
  await expect(page).toHaveURL(url('/pager?page=2'));
  await page.click('#third');
  await expect(page).toHaveURL(url('/pager?page=3'));
  await page.goBack();
  await expect(page.locator('#pager .page')).toHaveText('page 1');
});

test('live patch: a link to another path of the route keeps the state', async ({ page }) => {
  await page.goto('/books/red?page=1');
  await syncLV(page);
  await page.click('#pager button');
  await expect(page.locator('#pager .count')).toHaveText('1');
  await page.click('#blue');
  await expect(page.locator('#pager .book')).toHaveText('book blue');
  await expect(page.locator('#pager .page')).toHaveText('page 4');
  await expect(page).toHaveURL(url('/books/blue?page=4'));
  await page.goBack();
  await expect(page.locator('#pager .book')).toHaveText('book red');
  await expect(page.locator('#pager .count')).toHaveText('1');
});

test('live patch: a link to another view loads its page over HTTP', async ({ page }) => {
  await openPager(page);
  const loaded = page.waitForRequest((r) => r.isNavigationRequest() && r.url().endsWith('/hello'));
  await page.click('#elsewhere');
  await loaded;
  await syncLV(page);
  await expect(page).toHaveURL(url('/hello'));
  await page.goBack();
  await expect(page.locator('#pager .page')).toHaveText('page 1');
});

test('live patch: a new connection joins with the patched URL', async ({ page }) => {
  await openPager(page);
  await page.click('#second');
  await expect(page.locator('#pager .page')).toHaveText('page 2');
  await page.evaluate(() => { document.body.dataset.loaded = 'once'; window.liveSocket.disconnect(); });
  await page.evaluate(() => window.liveSocket.connect());
  await expect(page.locator('#pager .count')).toHaveText('0');
  await expect(page.locator('#pager .page')).toHaveText('page 2');
  await expect(page.locator('body')).toHaveAttribute('data-loaded', 'once');
});

test('live patch: Back while disconnected loads the page over HTTP', async ({ page }) => {
  await openPager(page);
  await page.click('#second');
  await expect(page.locator('#pager .page')).toHaveText('page 2');
  await page.evaluate(() => window.liveSocket.disconnect());
  await page.goBack();
  const loaded = page.waitForRequest((r) => r.isNavigationRequest() && r.url().endsWith('/pager?page=1'));
  await page.evaluate(() => window.liveSocket.connect());
  await loaded;
  await expect(page.locator('#pager .page')).toHaveText('page 1');
});

test.describe('in development mode', () => {
  test.use({ baseURL: 'http://127.0.0.1:4005' });

  test('live patch: a view without OnParams shows the error', async ({ page }) => {
    await page.goto('/counter');
    await syncLV(page);
    await page.evaluate(() => {
      document.querySelector('#counter').insertAdjacentHTML('beforebegin', '<a id="patch" href="?page=2" data-phx-link="patch" data-phx-link-state="push">2</a>');
    });
    await page.click('#patch');
    await expect(page.locator('#bennu-devtools-crash')).toContainText('has no method OnParams');
  });

  test('live patch: the Events tab lists its URL', async ({ page }) => {
    await openPager(page);
    await page.click('#second');
    await expect(page.locator('#pager .page')).toHaveText('page 2');
    await page.click('#bennu-devtools-badge');
    await page.click('#bennu-devtools-events-tab');
    const first = page.locator('#bennu-devtools-events > div').first();
    await expect(first).toContainText('patch');
    await expect(first).toContainText('/pager?page=2');
  });
});
