const { test, expect } = require('Bennu-e2e/test-fixtures');
const { syncLV } = require('Bennu-e2e/utils');

const open = async (context, path) => {
  const page = await context.newPage();
  expect((await page.goto(path)).status()).toBe(200);
  await syncLV(page);
  return page;
};

test.skip('tally: a click in one view updates every view of the same tally', async ({ context }) => {
  const first = await open(context, '/tally/shared');
  const second = await open(context, '/tally/shared');
  const other = await open(context, '/tally/other');

  await first.locator('#tally button.add').click();

  await expect(first.locator('#tally .total')).toHaveText('1');
  await expect(second.locator('#tally .total')).toHaveText('1');
  await expect(other.locator('#tally .total')).toHaveText('0');
});

test.skip('tally: a view opened later shows the total the actor kept', async ({ context }) => {
  const first = await open(context, '/tally/kept');
  await first.locator('#tally button.add').click();
  await expect(first.locator('#tally .total')).toHaveText('1');
  await first.close();

  const later = await open(context, '/tally/kept');
  await expect(later.locator('#tally .total')).toHaveText('1');
});

test.skip('tally: an actor calls back the one view that asked', async ({ context }) => {
  const first = await open(context, '/tally/echo');
  const second = await open(context, '/tally/echo');

  await first.locator('#tally button.ping').click();

  await expect(first.locator('#tally .pinged')).toHaveText('yes');
  await expect(second.locator('#tally .pinged')).toHaveText('no');
});
