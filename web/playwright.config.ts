import { defineConfig, devices } from '@playwright/test';

const url = 'http://127.0.0.1:8099';

// Tests the real binary with the embedded frontend, on sample data. Run it
// with `task e2e`, which builds the binary first.
export default defineConfig({
  testDir: 'e2e',
  // The sample data lives in the memory of one server, shared by all tests.
  workers: 1,
  reporter: 'list',
  use: { ...devices['Desktop Chrome'], baseURL: url, trace: 'retain-on-failure' },
  webServer: {
    // The quotes let cmd.exe accept forward slashes; it also adds ".exe".
    command: '"../bin/coreui"',
    env: { PANEL_FAKE: '1', PANEL_ADDR: '127.0.0.1:8099' },
    url: `${url}/healthz`,
    // Never test an old binary that is still running.
    reuseExistingServer: false,
  },
});
