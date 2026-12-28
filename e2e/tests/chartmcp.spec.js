const { test, expect } = require('Bennu-e2e/test-fixtures');
const { syncLV } = require('Bennu-e2e/utils');
const { execFileSync, spawn } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const readline = require('node:readline');

const chartmcpDir = path.join(__dirname, '..', '..', 'examples', 'chartmcp');

// startChartmcp builds chartmcp and starts it the way Claude does: as a
// child process that speaks MCP over stdio, one JSON-RPC message per line.
const startChartmcp = async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'chartmcp-'));
  const bin = path.join(dir, 'chartmcp');
  execFileSync('go', ['build', '-o', bin, '.'], { cwd: chartmcpDir });
  const proc = spawn(bin, [], { stdio: ['pipe', 'pipe', 'ignore'] });
  const waiting = new Map();
  readline.createInterface({ input: proc.stdout }).on('line', (line) => {
    const msg = JSON.parse(line);
    if (waiting.has(msg.id)) {
      waiting.get(msg.id)(msg);
      waiting.delete(msg.id);
    }
  });
  let lastID = 0;
  const request = (method, params) => new Promise((resolve) => {
    lastID += 1;
    waiting.set(lastID, resolve);
    proc.stdin.write(JSON.stringify({ jsonrpc: '2.0', id: lastID, method, params }) + '\n');
  });
  await request('initialize', {
    protocolVersion: '2025-06-18',
    capabilities: {},
    clientInfo: { name: 'bennu-e2e', version: '0' },
  });
  proc.stdin.write(JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' }) + '\n');
  const callTool = async (name, args) => {
    const reply = await request('tools/call', { name, arguments: args });
    expect(reply.error, `${name}: ${JSON.stringify(reply.error)}`).toBeUndefined();
    expect(reply.result.isError, `${name}: ${JSON.stringify(reply.result.content)}`).toBeFalsy();
    return reply.result.structuredContent;
  };
  const stop = () => {
    proc.kill();
    fs.rmSync(dir, { recursive: true, force: true });
  };
  return { callTool, stop };
};

// An MCP tool's change reaches every open live view of the chart.
test('chartmcp: add_bar over stdio updates both open views of the chart', async ({ page }) => {
  const mcp = await startChartmcp();
  const other = await page.context().newPage();
  try {
    const chart = await mcp.callTool('show_chart', { title: 'Revenue', values: [3, 5, 2, 8, 6] });
    await page.goto(chart.url);
    await other.goto(chart.url);
    await syncLV(page);
    await syncLV(other);
    await expect(page.locator('.bar')).toContainText('bars: 5');

    await mcp.callTool('add_bar', { id: chart.id, value: 4 });

    await expect(page.locator('.bar')).toContainText('bars: 6');
    await expect(other.locator('.bar')).toContainText('bars: 6');
    await expect(page.locator('.page svg rect')).toHaveCount(6);

    await other.locator('button').click();

    await expect(page.locator('.bar')).toContainText('bars: 7');
    const state = await mcp.callTool('get_chart', { id: chart.id });
    expect(state.values).toHaveLength(7);
  } finally {
    await other.close();
    mcp.stop();
  }
});
