import { defineConfig, devices } from "@playwright/test";

// Runs against the whole system started with `make start` (the page on :8081, which proxies /v1).
export default defineConfig({
  testDir: "e2e",
  // One worker: the gateway allows 10 sign-ins and 120 other requests a minute per address, and every
  // test here spends some of them. If a run starts failing in the end, wait a minute and run again.
  workers: 1,
  fullyParallel: false,
  reporter: [["list"]],
  use: { baseURL: process.env.E2E_BASE_URL ?? "http://localhost:8081", trace: "retain-on-failure" },
  projects: [
    { name: "desktop", use: { ...devices["Desktop Chrome"] } },
    // the phone repeats only what depends on the layout (tests marked @phone): the rest does not change with the width
    { name: "phone", use: { ...devices["Pixel 7"] }, grep: /@phone/ },
  ],
});
