const { test, expect } = require('Bennu-e2e/test-fixtures');
const { syncLV } = require('Bennu-e2e/utils');

test('counters-actors: a count outlasts a reload and reaches a second tab', async ({ page }) => {
  await page.goto('/counters/new');
  await expect(page).toHaveURL(/\/counters\/\d+$/);
  await syncLV(page);
  await page.getByRole('button', { name: 'Add one' }).click();
  await page.getByRole('button', { name: 'Add one' }).click();
  await expect(page.locator('.count')).toHaveText('2');

  await page.reload();
  await expect(page.locator('.count')).toHaveText('2');

  const other = await page.context().newPage();
  try {
    await other.goto(page.url());
    await syncLV(other);
    await syncLV(page);
    await other.getByRole('button', { name: 'Subtract one' }).click();
    await expect(page.locator('.count')).toHaveText('1');
    await other.getByRole('button', { name: 'Reset' }).click();
    await expect(page.locator('.count')).toHaveText('0');
  } finally {
    await other.close();
  }
});
