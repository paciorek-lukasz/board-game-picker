import AxeBuilder from "@axe-core/playwright";
import { expect, test, type BrowserContext, type Page } from "@playwright/test";
import { putOnOwnedShelf, registerNewAccount } from "./helpers";

const gameLinks = (page: Page) => page.locator('main a[href^="/games/"]');

test("a guest is sent to sign in from the recommendations and from tonight", async ({ page }) => {
  await page.goto("/recommendations");
  await expect(page).toHaveURL(/\/login$/);
  await page.goto("/tonight");
  await expect(page).toHaveURL(/\/login$/);
});

// One account for the tests below, which build on each other.
test.describe.serial("a signed-in person with a growing shelf", () => {
  let context: BrowserContext;
  let page: Page;

  test.beforeAll(async ({ browser }, testInfo) => {
    context = await browser.newContext(testInfo.project.use);
    page = await context.newPage();
    await registerNewAccount(page);
  });
  test.afterAll(async () => {
    await context.close();
  });

  test("an empty shelf still gets new games to try, and the conditions go into the address @phone", async () => {
    await page.goto("/recommendations");
    await expect(gameLinks(page).first()).toBeVisible();

    await page.getByRole("button", { name: "Conditions" }).click();
    const dialog = page.getByRole("dialog", { name: "Conditions" });
    await dialog.getByRole("button", { name: "2", exact: true }).click();
    await dialog.getByRole("button", { name: "Show games" }).click();

    await expect(dialog).toBeHidden();
    await expect(page).toHaveURL(/players_count=2/);
    await expect(page.getByRole("button", { name: "Conditions · 1" })).toBeVisible();
  });

  test("games like your favorites ask for ratings first @phone", async () => {
    await page.goto("/recommendations");
    await page.getByRole("button", { name: "Like your favorites" }).click();

    await expect(page).toHaveURL(/mode=ratings/);
    await expect(page.getByText("Rate a few more games")).toBeVisible();
    await expect(page.getByRole("link", { name: "Go to your shelf" })).toBeVisible();
  });

  test("tonight says what is missing when there is nothing on the shelf @phone", async () => {
    await page.goto("/tonight");
    await page.getByRole("button", { name: "Pick a game" }).click();

    await expect(page.getByRole("alert")).toContainText("Add some games to your owned shelf first");
  });

  test("with rated games on the shelf, tonight picks one and favorites recommends more @phone", async () => {
    await putOnOwnedShelf(page, 1, 8);
    await putOnOwnedShelf(page, 2, 8);
    await putOnOwnedShelf(page, 3, 8);

    await page.goto("/tonight");
    await page.getByRole("button", { name: "Pick a game" }).click();
    await expect(page.getByText("Tonight you play")).toBeVisible();
    await expect(page.getByRole("button", { name: "Pick another" })).toBeVisible();

    await page.getByRole("button", { name: "6", exact: true }).click();
    await page.getByRole("button", { name: "≤ 30 min" }).click();
    await page.getByRole("button", { name: "Pick another" }).click();
    await expect(page.getByRole("alert")).toContainText("None of the games you own fits");

    await page.goto("/recommendations?mode=ratings");
    await expect(gameLinks(page).first()).toBeVisible();
  });

  test("the recommendations, their conditions and tonight have no accessibility violations @phone", async () => {
    for (const theme of ["light", "dark"] as const) {
      await page.evaluate((chosen) => localStorage.setItem("theme", chosen), theme);
      const check = async (where: string) => {
        const result = await new AxeBuilder({ page })
          .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
          .analyze();
        expect(result.violations, `${where} in the ${theme} theme`).toEqual([]);
      };

      await page.goto("/recommendations");
      await expect(gameLinks(page).first()).toBeVisible();
      await check("the recommendations");
      await page.getByRole("button", { name: "Conditions" }).click();
      await expect(page.getByRole("dialog", { name: "Conditions" })).toBeVisible();
      await check("the conditions");
      await page.keyboard.press("Escape");

      await page.goto("/recommendations?mode=ratings");
      await expect(gameLinks(page).first()).toBeVisible();
      await check("the games like your favorites");

      await page.goto("/tonight");
      await page.getByRole("button", { name: "Pick a game" }).click();
      await expect(page.getByText("Tonight you play")).toBeVisible();
      await check("tonight");
    }
  });
});
