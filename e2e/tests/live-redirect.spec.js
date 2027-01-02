const { test, expect } = require('Bennu-e2e/test-fixtures');
const { syncLV } = require('Bennu-e2e/utils');

const url = (path) => new RegExp(path.replace(/[?]/g, '\\?') + '$');

// openPager opens page 1, counts to 1, and marks the document, which a page load would reset.
const openPager = async (page) => {
  await page.goto('/pager?page=1');
  await syncLV(page);
  await page.click('#pager button');
  await expect(page.locator('#pager .count')).toHaveText('1');
  await page.evaluate(() => { document.body.dataset.loaded = 'once'; });
};

const expectNoPageLoad = (page) => expect(page.locator('body')).toHaveAttribute('data-loaded', 'once');

// addLink puts a link into the page, outside the view.
const addLink = (page, href, type) => page.evaluate(([href, type]) => {
  document.body.insertAdjacentHTML('afterbegin', `<a id="added" href="${href}" data-phx-link="${type}" data-phx-link-state="push">Go</a>`);
}, [href, type]);

test('live redirect: a patch link to another view starts it over the same connection', async ({ page }) => {
  await openPager(page);
  await page.click('#elsewhere');
  await expect(page.locator('h1')).toHaveText('Hello, world!');
  await expect(page).toHaveURL(url('/hello'));
  await page.goBack();
  await expect(page.locator('#pager .page')).toHaveText('page 1');
  await expect(page.locator('#pager .count')).toHaveText('0');
  await page.click('#pager button');
  await expect(page.locator('#pager .count')).toHaveText('1');
  await expectNoPageLoad(page);
});

test('live redirect: a redirect link starts another view over the same connection', async ({ page }) => {
  await openPager(page);
  await addLink(page, '/books/red?page=7', 'redirect');
  await page.click('#added');
  await expect(page.locator('#pager .book')).toHaveText('book red');
  await expect(page.locator('#pager .count')).toHaveText('0');
  await expect(page).toHaveURL(url('/books/red?page=7'));
  await page.click('#blue');
  await expect(page.locator('#pager .book')).toHaveText('book blue');
  await expectNoPageLoad(page);
});

test('live redirect: a new connection joins the view of the last link', async ({ page }) => {
  await openPager(page);
  await addLink(page, '/books/red?page=7', 'redirect');
  await page.click('#added');
  await expect(page.locator('#pager .book')).toHaveText('book red');
  await page.click('#pager button');
  await expect(page.locator('#pager .count')).toHaveText('1');
  await page.evaluate(() => window.liveSocket.disconnect());
  await page.evaluate(() => window.liveSocket.connect());
  await expect(page.locator('#pager .count')).toHaveText('0');
  await expect(page.locator('#pager .book')).toHaveText('book red');
  await expectNoPageLoad(page);
});

test('live redirect: Back while disconnected starts the view at the next connection', async ({ page }) => {
  await openPager(page);
  await page.click('#second');
  await expect(page.locator('#pager .page')).toHaveText('page 2');
  await page.evaluate(() => window.liveSocket.disconnect());
  await page.goBack();
  await page.evaluate(() => window.liveSocket.connect());
  await expect(page.locator('#pager .page')).toHaveText('page 1');
  await expectNoPageLoad(page);
});

for (const type of ['patch', 'redirect']) {
  test(`live redirect: a ${type} link to another group loads the page over HTTP`, async ({ page }) => {
    await openPager(page);
    await addLink(page, '/vault', type);
    const loaded = page.waitForRequest((r) => r.isNavigationRequest() && r.url().endsWith('/vault'));
    await page.click('#added');
    await loaded;
    await syncLV(page);
    await expect(page.locator('h1')).toHaveText('Hello, world!');
    await expect(page).toHaveURL(url('/vault'));
  });
}

test.describe('in development mode', () => {
  test.use({ baseURL: 'http://127.0.0.1:4005' });

  test('live redirect: the Events tab lists the join of the new view', async ({ page }) => {
    await openPager(page);
    await page.click('#elsewhere');
    await expect(page.locator('h1')).toHaveText('Hello, world!');
    await page.click('#bennu-devtools-badge');
    await page.click('#bennu-devtools-events-tab');
    const first = page.locator('#bennu-devtools-events > div').first();
    await expect(first).toContainText('join');
    await expect(first).toContainText('/hello');
  });

  test('live redirect: Refresh in the crash panel reloads the view of the last link', async ({ page }) => {
    await openPager(page);
    await addLink(page, '/dev/probe?from=pager', 'redirect');
    await page.click('#added');
    await page.click('#probe-boom');
    const refresh = page.locator('#bennu-devtools-crash a', { hasText: 'Refresh' });
    await Promise.all([page.waitForEvent('load'), refresh.click()]);
    await expect(page).toHaveURL(url('/dev/probe?from=pager'));
    await expect(page.locator('#probe-left')).toBeVisible();
  });
});
