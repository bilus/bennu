const { execFileSync, spawn } = require('node:child_process');
const { once } = require('node:events');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { test, expect } = require('Bennu-e2e/test-fixtures');
const { syncLV } = require('Bennu-e2e/utils');

const urls = [4030, 4031, 4032].map((port) => `http://127.0.0.1:${port}`);

// The test starts the replicas itself, since it ends one of them.
let dir;
let replicas = [];

test.beforeAll(async ({ request }) => {
  test.setTimeout(120_000);
  dir = fs.mkdtempSync(path.join(os.tmpdir(), 'counter-nats-actors-'));
  const program = path.join(dir, 'program');
  execFileSync('go', ['build', '-o', program, '.'], { cwd: path.join(__dirname, '..'), stdio: 'inherit' });
  replicas = urls.map((_, i) => spawn(program, ['-replica', String(i), '-store', dir], { stdio: 'inherit' }));
  for (const url of urls) {
    await expect(async () => expect(await request.get(url)).toBeOK()).toPass({ timeout: 30_000 });
  }
});

test.afterAll(async () => {
  await Promise.all(replicas.map(stop));
  fs.rmSync(dir, { recursive: true, force: true });
});

async function stop(replica) {
  if (replica.exitCode !== null || replica.signalCode !== null) return;
  const exit = once(replica, 'exit');
  replica.kill('SIGTERM');
  await exit;
}

const expectCounter = async (page, count, owner) => {
  await expect(page.locator('.count')).toHaveText(count);
  await expect(page.locator('.owner')).toHaveText(owner);
};

test('counter-nats-actors: the count outlasts the replica that runs its actor', async ({ page }) => {
  test.setTimeout(60_000);
  await page.goto(`${urls[0]}/counters/new`);
  await expect(page).toHaveURL(/\/counters\/\w+$/);
  await syncLV(page);
  await page.getByRole('button', { name: 'Add one' }).click();
  await expectCounter(page, '1', 'replica-0');

  const { pathname } = new URL(page.url());
  const otherPage = await page.context().newPage();
  await page.goto(urls[1] + pathname);
  await otherPage.goto(urls[2] + pathname);
  await syncLV(page);
  await syncLV(otherPage);
  await expectCounter(otherPage, '1', 'replica-0');
  await page.getByRole('button', { name: 'Add one' }).click();
  await expectCounter(otherPage, '2', 'replica-0');

  await stop(replicas[0]);
  // A click fails while the two servers left elect a leader. It gets at most 5 seconds for that.
  await expect(async () => {
    await page.getByRole('button', { name: 'Add one' }).click();
    await expect(page.locator('.count')).toHaveText('3', { timeout: 7_000 });
  }).toPass({ timeout: 40_000 });
  await expectCounter(page, '3', 'replica-1');
  await expect(page.getByRole('alert')).toHaveCount(0);
  await expectCounter(otherPage, '3', 'replica-1');
  await otherPage.getByRole('button', { name: 'Subtract one' }).click();
  await expectCounter(page, '2', 'replica-1');
});
