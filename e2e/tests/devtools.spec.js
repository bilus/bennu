// Code generated from BOOK.org by make tangle. DO NOT EDIT.

const { test, expect } = require('Bennu-e2e/test-fixtures');
const { syncLV } = require('Bennu-e2e/utils');

// The fixture server on port 4005 runs in development mode, and the one on
// port 4004 without it.
test.use({ baseURL: 'http://127.0.0.1:4005' });

test('devtools: the devtools container joins beside the page', async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  await expect(page.locator('#bennu-devtools')).toHaveCount(1);
  await expect(page.locator('[data-phx-session].phx-connected')).toHaveCount(2);
});

test("devtools: a mount's warning shows the badge with its count", async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  await expect(page.locator('#bennu-devtools-badge')).toHaveText('1');
});

test('devtools: a click on the badge lists the warnings', async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  await page.click('#probe-warn');
  await expect(page.locator('#bennu-devtools-badge')).toHaveText('2');
  await page.click('#bennu-devtools-badge');
  const warnings = page.locator('#bennu-devtools-warnings');
  await expect(warnings).toContainText('mounted');
  await expect(warnings).toContainText('low stock');
  await expect(warnings).toContainText('left=2');
});

// An event for a row that never existed puts its warning in the panel.
test('devtools: an event for a missing component lists a warning', async ({ page }) => {
  await page.goto('/rows');
  await syncLV(page);
  await page.click('#stale');
  await syncLV(page);
  await expect(page.locator('#bennu-devtools-badge')).toHaveText('1');
  await page.click('#bennu-devtools-badge');
  const warnings = page.locator('#bennu-devtools-warnings');
  await expect(warnings).toContainText('did not include');
  await expect(warnings).toContainText('event=Items[999]:Inc');
});

test('devtools: the warnings panel keeps the last 100 warnings', async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  for (let i = 0; i < 100; i++) {
    await page.click('#probe-warn');
  }
  await expect(page.locator('#bennu-devtools-badge')).toHaveText('101');
  const rows = page.locator('#bennu-devtools-warnings > div');
  await expect(rows).toHaveCount(100);
  await expect(rows.first()).toContainText('low stock');
});

test('devtools: a panic opens the crash panel', async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  await page.click('#probe-boom');
  const crash = page.locator('#bennu-devtools-crash');
  await expect(crash).toContainText('boom');
  await expect(crash).toContainText('Boom');
  await expect(crash).toContainText('devprobe.go');
});

test('devtools: a panic leaves the page as it was until Refresh', async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  const left = page.locator('#probe-left');
  await page.click('#probe-take');
  await expect(left).toHaveText('1');
  await page.click('#probe-boom');
  const crash = page.locator('#bennu-devtools-crash');
  await expect(crash).toBeVisible();
  // A page that joined again is connected too, and shows 2.
  await expect(page.locator('[data-phx-main]')).toHaveClass(/phx-connected/);
  await expect(left).toHaveText('1');
  await Promise.all([page.waitForEvent('load'), crash.locator('a', { hasText: 'Refresh' }).click()]);
  await syncLV(page);
  await expect(left).toHaveText('2');
});

test('devtools: Refresh reloads the page and clears the crash panel', async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  await page.click('#probe-boom');
  const crash = page.locator('#bennu-devtools-crash');
  await expect(crash).toBeVisible();
  await Promise.all([page.waitForEvent('load'), crash.locator('a', { hasText: 'Refresh' }).click()]);
  await syncLV(page);
  await expect(crash).toHaveCount(0);
});

test('devtools: a crashed dead render keeps its crash panel after the join', async ({ page }) => {
  const response = await page.goto('/dev/crash');
  expect(response.status()).toBe(500);
  await syncLV(page);
  const crash = page.locator('#bennu-devtools-crash');
  await expect(crash).toContainText('panic: factory boom');
  await expect(crash).toContainText('dead render');
  await expect(crash).toContainText('devprobe.go');
  await expect(page.locator('[data-phx-main]')).toHaveCount(0);
});

test('devtools: a crashed join shows its crash and keeps the page connected', async ({ page }) => {
  await page.goto('/dev/join-crash');
  await syncLV(page);
  const crash = page.locator('#bennu-devtools-crash');
  await expect(crash).toContainText('panic: connected mount boom');
  await expect(crash.locator('.bennu-devtools-crash-body > div').first()).toContainText('join');
  await expect(crash).toContainText('devprobe.go');
  await expect(page.locator('[data-phx-main]')).toHaveClass(/phx-connected/);
});

test('devtools: without development mode the page has no devtools', async ({ page }) => {
  await page.goto('http://127.0.0.1:4004/dev/probe');
  await syncLV(page);
  await expect(page.locator('#bennu-devtools')).toHaveCount(0);
});

const events = (page) => page.locator('#bennu-devtools-events > div');

const openEvents = async (page) => {
  await page.click('#bennu-devtools-badge');
  await page.click('#bennu-devtools-events-tab');
  await expect(page.locator('#bennu-devtools-events')).toBeVisible();
};

test('devtools: the Events tab lists a click of the page and none of its own', async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  await openEvents(page);
  await expect(events(page)).toHaveCount(1);
  await expect(events(page).first()).toContainText('join');
  await expect(events(page).first()).toContainText('/dev/probe');
  await page.click('#probe-take');
  await expect(events(page)).toHaveCount(2);
  await expect(events(page).first()).toContainText('client event');
  await expect(events(page).first()).toContainText('Take');
  await expect(events(page).first()).toContainText(/\d+\.\d ms/);
  await page.click('#bennu-devtools-warnings-tab');
  await expect(page.locator('#bennu-devtools-events')).toBeHidden();
  await expect(page.locator('#bennu-devtools-warnings')).toBeVisible();
  await page.click('#probe-take');
  await page.click('#bennu-devtools-events-tab');
  await expect(events(page)).toHaveCount(3);
});

test('devtools: each event shows the PID of its process', async ({ page }) => {
  await page.goto('/tally/events');
  await syncLV(page);
  await openEvents(page);
  await page.locator('#tally button.add').click();
  const pid = (name) => events(page).filter({ hasText: name }).first().locator('.bennu-devtools-event-pid');
  await expect(pid('client event')).toHaveText(/^\w+\.\d+$/);
  await expect(pid('join')).toHaveText(await pid('client event').textContent());
  await expect(pid('Announce')).toHaveText(/^\w+\.\d+$/);
  await expect(pid('Announce')).not.toHaveText(await pid('client event').textContent());
});

test('devtools: the Events tab marks a failed event', async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  await openEvents(page);
  await page.click('#probe-boom');
  const failed = page.locator('#bennu-devtools-events > .bennu-devtools-failed');
  await expect(failed).toHaveCount(1);
  await expect(failed).toContainText('Boom');
  await expect(events(page).getByText('failed', { exact: true })).toHaveCount(1);
  await expect(failed.getByText('failed', { exact: true })).toBeVisible();
});

test("devtools: each page lists its own event of a broadcast and the actors that it called", async ({ context }) => {
  const open = async () => {
    const page = await context.newPage();
    await page.goto('/tally/events');
    await syncLV(page);
    await openEvents(page);
    return page;
  };
  const first = await open();
  const second = await open();
  await expect(events(second)).toHaveCount(2); // the join and its call of Total

  await first.locator('#tally button.add').click();

  await expect(events(second)).toHaveCount(3);
  await expect(events(second).first()).toContainText('Added');
  await expect(events(second).filter({ hasText: 'Announce' })).toHaveCount(0);
  await expect(events(first).filter({ hasText: 'Added' })).toHaveCount(1);
  // The click called Add and Announce of the tally, so their rows are indented.
  const called = first.locator('#bennu-devtools-events > .bennu-devtools-called');
  await expect(called.filter({ hasText: 'Announce' })).toHaveCount(1);
  await expect(called.filter({ hasText: 'Add' })).toHaveCount(1);
});

test('devtools: the Events tab filters by name', async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  await openEvents(page);
  await page.click('#probe-take');
  await page.click('#probe-warn');
  await expect(events(page)).toHaveCount(3);
  await page.fill('#bennu-devtools-filter input', 'TAK');
  await expect(events(page)).toHaveCount(1);
  await expect(events(page)).toContainText('Take');
  await page.click('#probe-take');
  await expect(events(page)).toHaveCount(2);
  await page.press('#bennu-devtools-filter input', 'Enter');
  await syncLV(page);
  await expect(events(page)).toHaveCount(2);
  await page.fill('#bennu-devtools-filter input', '');
  await expect(events(page)).toHaveCount(4);
});

test('devtools: Errors only hides the events without a failure', async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  await openEvents(page);
  await page.click('#probe-take');
  await page.click('#probe-boom');
  await expect(events(page)).toHaveCount(3);
  await page.click('#bennu-devtools-errors-only');
  await expect(events(page)).toHaveCount(1);
  await expect(events(page)).toContainText('Boom');
  await page.click('#bennu-devtools-errors-only');
  await expect(events(page)).toHaveCount(3);
});

test('devtools: a click on an event shows its details until the next click', async ({ page }) => {
  await page.goto('/tally/events');
  await syncLV(page);
  await openEvents(page);
  await page.locator('#tally button.add').click();
  const added = events(page).filter({ hasText: 'Added' });
  await expect(added).toHaveCount(1);
  const details = page.locator('#bennu-devtools-events dl');
  await expect(details).toHaveCount(0);
  await added.locator('button').click();
  await expect(details).toHaveCount(1);
  for (const key of ['id', 'pid', 'process', 'name', 'start', 'cause', 'origin', 'args', 'handler', 'render']) {
    await expect(details.locator('dt').filter({ hasText: new RegExp(`^${key}$`) })).toHaveCount(1);
  }
  // Later events move the row down and keep it open.
  const id = await details.locator('dd').first().textContent();
  await page.locator('#bennu-devtools-filter input').fill('added');
  await page.locator('#tally button.add').click();
  await expect(events(page)).toHaveCount(2);
  await expect(details.locator('dd').first()).toHaveText(id);
  await events(page).last().locator('button').click();
  await expect(details).toHaveCount(0);
});

test('devtools: Clear empties the Events tab', async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  await openEvents(page);
  await page.click('#probe-take');
  await expect(events(page)).toHaveCount(2);
  await page.click('#bennu-devtools-clear');
  await expect(events(page)).toHaveCount(0);
  await expect(page.locator('#bennu-devtools-events-tab')).toHaveText('Events 0');
  await page.click('#probe-take');
  await expect(events(page)).toHaveCount(1);
});

test('devtools: Pause keeps the list and counts the new events', async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  await openEvents(page);
  const paused = page.locator('#bennu-devtools-paused');
  await expect(paused).toHaveCount(0);
  await page.click('#bennu-devtools-pause');
  await expect(paused).toHaveText('0 new events');
  await page.click('#probe-take');
  await expect(paused).toHaveText('1 new event');
  await page.click('#probe-warn');
  await expect(paused).toHaveText('2 new events');
  await expect(events(page)).toHaveCount(1);
  await page.click('#bennu-devtools-pause');
  await expect(paused).toHaveCount(0);
  await expect(events(page)).toHaveCount(3);
  await expect(events(page).first()).toContainText('Warn');
  await expect(events(page).last()).toContainText('join');
});

test('devtools: Clear during a pause drops the new events', async ({ page }) => {
  await page.goto('/dev/probe');
  await syncLV(page);
  await openEvents(page);
  const paused = page.locator('#bennu-devtools-paused');
  await page.click('#bennu-devtools-pause');
  await page.click('#probe-take');
  await expect(paused).toHaveText('1 new event');
  await page.click('#bennu-devtools-clear');
  await expect(paused).toHaveText('0 new events');
  await expect(events(page)).toHaveCount(0);
  await page.click('#probe-warn');
  await expect(paused).toHaveText('1 new event');
  await page.click('#bennu-devtools-pause');
  await expect(events(page)).toHaveCount(1);
  await expect(events(page)).toContainText('Warn');
});

test('devtools: the panels fit into a narrow window', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  await page.goto('/dev/probe');
  await syncLV(page);
  await openEvents(page);
  await page.click('#probe-boom');
  for (const id of ['#bennu-devtools-panel', '#bennu-devtools-crash']) {
    await expect(page.locator(id)).toBeVisible();
    const box = await page.locator(id).boundingBox();
    expect(box.x).toBeGreaterThanOrEqual(0);
    expect(box.x + box.width).toBeLessThanOrEqual(320);
  }
});
