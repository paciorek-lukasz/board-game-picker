import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const demoPassword = process.env.E2E_DEMO_PASSWORD;
const demoUsername = "demo.collector";

async function signInThroughTheForm(page: Page) {
  await page.getByLabel("Username").fill(demoUsername);
  await page.getByLabel("Password").fill(demoPassword ?? "");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
}

test.describe("with the demo account", () => {
  test.skip(!demoPassword, "set E2E_DEMO_PASSWORD (make web-e2e does it from .local/seed.env)");

  test("signing in survives a reload and signing out ends the session @phone", async ({ page }) => {
    await page.goto("/login");
    await signInThroughTheForm(page);
    await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();

    await page.reload();
    await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();

    await page.getByRole("button", { name: "Sign out" }).click();
    await expect(page.getByRole("link", { name: "Sign in" })).toBeVisible();
    await page.reload();
    await expect(page.getByRole("link", { name: "Sign in" })).toBeVisible();
  });

  test("a guest is sent to sign in and comes back to the page they wanted", async ({ page }) => {
    await page.goto("/shelf");
    await expect(page).toHaveURL(/\/login$/);

    await signInThroughTheForm(page);

    await expect(page).toHaveURL(/\/shelf$/);
    await expect(page.getByRole("heading", { name: "Your shelf" })).toBeVisible();
  });
});

test("a wrong password says so and keeps the visitor on the form", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("Username").fill(demoUsername);
  await page.getByLabel("Password").fill("definitely-not-the-password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();

  await expect(page.getByRole("alert")).toContainText("Wrong username or password");
  await expect(page).toHaveURL(/\/login$/);
});

test("an unknown address still gets the app, and the page has a strict CSP", async ({ page }) => {
  const response = await page.goto("/some/unknown/address");

  expect(response?.headers()["content-security-policy"]).toContain("default-src 'self'");
  await expect(page.getByRole("heading", { name: "This page isn't here" })).toBeVisible();
});

test("the theme can be switched and is remembered", async ({ page }) => {
  await page.goto("/login");
  const html = page.locator("html");
  const startedDark = await html.evaluate((element) => element.classList.contains("dark"));

  await page.getByRole("button", { name: /Switch to (dark|light) theme/ }).click();
  await expect(html).toHaveClass(startedDark ? /^(?!.*dark)/ : /dark/);

  await page.reload();
  const afterReload = await html.evaluate((element) => element.classList.contains("dark"));
  expect(afterReload).toBe(!startedDark);
});

for (const theme of ["light", "dark"] as const) {
  test(`the sign-in and register pages have no accessibility violations (${theme}) @phone`, async ({
    page,
  }) => {
    await page.addInitScript((chosen) => localStorage.setItem("theme", chosen), theme);
    for (const path of ["/login", "/register", "/"]) {
      await page.goto(path);
      await expect(page.locator("main")).toBeVisible();
      const result = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
        .analyze();
      expect(result.violations, `${path} in the ${theme} theme`).toEqual([]);
    }
  });
}
