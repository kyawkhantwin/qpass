import { resolve } from "node:path"
import { defineConfig, devices } from "@playwright/test"

const cwd = resolve(import.meta.dirname, "../..")

export default defineConfig({
  testDir: ".",
  testMatch: "**/*.spec.ts",
  fullyParallel: true,
  timeout: 60_000,
  use: { ...devices["Desktop Chrome"], channel: process.env.QPASS_E2E_BROWSER_CHANNEL, trace: "retain-on-failure" },
  reporter: process.env.CI ? "github" : "list",
  webServer: [
    { cwd, command: "pnpm --filter @qms/admin dev", env: { APP_ORIGIN: "http://localhost:3000" }, url: "http://localhost:3000/login", reuseExistingServer: !process.env.CI, timeout: 120_000 },
    { cwd, command: "pnpm --filter @qms/cashier dev", env: { APP_ORIGIN: "http://localhost:3001" }, url: "http://localhost:3001/login", reuseExistingServer: !process.env.CI, timeout: 120_000 },
    { cwd, command: "pnpm --filter @qms/display dev", env: { APP_ORIGIN: "http://localhost:3002" }, url: "http://localhost:3002/setup", reuseExistingServer: !process.env.CI, timeout: 120_000 },
  ],
})
