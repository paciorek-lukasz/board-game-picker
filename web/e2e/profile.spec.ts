import AxeBuilder from "@axe-core/playwright";
import { expect, test, type BrowserContext, type Page } from "@playwright/test";
import { registerNewAccount } from "./helpers";

test("a guest is sent to sign in from the profile pages", async ({ page }) => {
  await page.goto("/profile");
  await expect(page).toHaveURL(/\/login$/);
  await page.goto("/users/demo.collector");
  await expect(page).toHaveURL(/\/login$/);
});

test.describe.serial("a signed-in person and their profile", () => {
  let context: BrowserContext;
  let page: Page;
  let username: string;

  test.beforeAll(async ({ browser }, testInfo) => {
    context = await browser.newContext(testInfo.project.use);
    page = await context.newPage();
    username = await registerNewAccount(page);
  });
  test.afterAll(async () => {
    await context.close();
  });

  test("the profile is changed and others see the change @phone", async () => {
    await page.goto("/profile");
    await page.getByLabel("Display name").fill("Zofia Test");
    await page.getByLabel("Country").fill("Poland");
    await page.getByLabel("About you").fill("I like heavy euros.");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByRole("status")).toHaveText("Saved.");

    await page.goto(`/users/${username}`);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Zofia Test");
    await expect(page.getByText("I like heavy euros.")).toBeVisible();
    await expect(page.getByText(/Poland/)).toBeVisible();
  });

  test("the name in the menu follows the change without a reload", async () => {
    await page.goto("/profile");
    await page.getByLabel("Display name").fill("Renamed Person");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByRole("status")).toHaveText("Saved.");

    await expect(page.getByRole("link", { name: "Your profile" })).toContainText("Renamed Person");
  });

  test("another person's profile is shown, and an unknown one is not found @phone", async () => {
    await page.goto("/users/demo.collector");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.getByText("@demo.collector")).toBeVisible();

    await page.goto("/users/nobody.like.this");
    await expect(page.getByRole("heading", { name: "User not found" })).toBeVisible();
  });

  test("a person who is not an admin has no admin menu and no access @phone", async () => {
    await page.goto("/");
    await expect(page.getByRole("link", { name: "Admin" })).toHaveCount(0);

    await page.goto("/admin/users");
    await expect(page.getByRole("heading", { name: "No access" })).toBeVisible();
  });

  test("the profile pages have no accessibility violations @phone", async () => {
    for (const theme of ["light", "dark"] as const) {
      await page.evaluate((chosen) => localStorage.setItem("theme", chosen), theme);
      for (const path of ["/profile", `/users/${username}`]) {
        await page.goto(path);
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
        const result = await new AxeBuilder({ page })
          .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
          .analyze();
        expect(result.violations, `${path} in the ${theme} theme`).toEqual([]);
      }
    }
  });
});
