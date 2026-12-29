const { test, expect } = require('Bennu-e2e/test-fixtures');
const { syncLV } = require('Bennu-e2e/utils');

// The second replica of the program, which playwright.config.js starts beside the first.
const otherReplica = 'http://127.0.0.1:4021';

test('counters-nats: a click in one replica shows in the page of another', async ({ page }) => {
  await page.goto('/counters/new');
  await expect(page).toHaveURL(/\/counters\/\w+$/);
  await syncLV(page);
  await page.getByRole('button', { name: 'Add one' }).click();
  await page.getByRole('button', { name: 'Add one' }).click();
  await expect(page.locator('.count')).toHaveText('2');

  const other = await page.context().newPage();
  try {
    await other.goto(otherReplica + new URL(page.url()).pathname);
    await syncLV(other);
    await expect(other.locator('.count')).toHaveText('2');

    await other.getByRole('button', { name: 'Subtract one' }).click();
    await expect(page.locator('.count')).toHaveText('1');
    await page.getByRole('button', { name: 'Reset' }).click();
    await expect(other.locator('.count')).toHaveText('0');
  } finally {
    await other.close();
  }
});
