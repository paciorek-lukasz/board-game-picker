import { defineConfig, devices } from "@playwright/test";

// Runs against the whole system started with `make start` (the page on :8081, which proxies /v1).
export default defineConfig({
  testDir: "e2e",
  workers: 1, // the sign-in limit is 10 a minute per address: do not spend it in parallel
  fullyParallel: false,
  reporter: [["list"]],
  use: { baseURL: process.env.E2E_BASE_URL ?? "http://localhost:8081", trace: "retain-on-failure" },
  projects: [
    { name: "desktop", use: { ...devices["Desktop Chrome"] } },
    { name: "phone", use: { ...devices["Pixel 7"] } },
  ],
});
