import { mkdirSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { defineConfig, devices } from '@playwright/test'

// Runs against the real Go binary with the built web app inside it, and the
// database that SOPHIDORA_DATABASE_URL names. Tests start signed in. E2E_PORT is
// for a computer where 8080 is taken.
const site = `127.0.0.1:${process.env.E2E_PORT ?? 8080}`

const exports = join(tmpdir(), 'sophidora-e2e-exports')
mkdirSync(exports, { recursive: true })

export default defineConfig({
  testDir: 'e2e',
  globalSetup: './e2e/setup.ts',
  forbidOnly: !!process.env.CI,
  reporter: [['list'], ['html', { open: 'never' }]],
  use: { baseURL: `http://${site}`, storageState: 'e2e/.session.json', trace: 'retain-on-failure' },
  webServer: { command: '../sophidora', url: `http://${site}/healthz`, env: { SOPHIDORA_ADDR: site, SOPHIDORA_IMPORT_DIR: exports } },
  projects: [
    { name: 'desktop', use: { ...devices['Desktop Chrome'] } },
    { name: 'phone', use: { ...devices['Pixel 7'] } },
  ],
})
