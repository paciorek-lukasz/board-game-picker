import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const gameLinks = (page: Page) => page.locator('main a[href^="/games/"]');

test("the catalog shows the first page of games to a guest", async ({ page }) => {
  await page.goto("/");

  await expect(gameLinks(page)).toHaveCount(24);
  await expect(page.getByText(/[\d,]+ games/)).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Pages" })).toContainText(/Page 1 of \d+/);
});

test("searching by name narrows the list and puts the search in the address", async ({ page }) => {
  await page.goto("/");

  await page.getByRole("searchbox", { name: "Search games by name" }).fill("brass");

  await expect(page).toHaveURL(/name_contains=brass/);
  await expect(page.getByRole("link", { name: /Brass: Birmingham/ })).toBeVisible();
  await expect(gameLinks(page).first()).toBeVisible();
  expect(await gameLinks(page).count()).toBeLessThan(24);
});

test("a search with no result says so", async ({ page }) => {
  await page.goto("/?name_contains=zzzzzzzz");

  await expect(page.getByText("No games match.")).toBeVisible();
});

test("the filters window applies players and mechanics and the chips take them away @phone", async ({
  page,
}) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Filters" }).click();
  const dialog = page.getByRole("dialog", { name: "Filters" });

  await dialog.getByRole("button", { name: "2", exact: true }).click();
  await dialog.getByRole("searchbox", { name: "Search mechanics" }).fill("Deck");
  await dialog.getByRole("checkbox").first().check();
  await dialog.getByRole("button", { name: "Show results" }).click();

  await expect(dialog).toBeHidden();
  await expect(page).toHaveURL(/min_players=2&max_players=2/);
  await expect(page).toHaveURL(/mechanics=/);
  await expect(page.getByRole("button", { name: "Remove filter: 2 players" })).toBeVisible();

  await page.getByRole("button", { name: "Remove filter: 2 players" }).click();
  await expect(page).not.toHaveURL(/min_players/);
  await expect(page).toHaveURL(/mechanics=/);
});

test("the pages turn, jump to the first and the last, and a reload stays on the same page @phone", async ({
  page,
}) => {
  await page.goto("/");
  const pages = page.getByRole("navigation", { name: "Pages" });
  const firstGame = await gameLinks(page).first().getAttribute("href");
  await expect(page.getByRole("button", { name: "First page" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Previous" })).toBeDisabled();

  await page.getByRole("button", { name: "Next" }).click();

  await expect(page).toHaveURL(/page=2/);
  await expect(pages).toContainText(/Page 2 of/);
  await expect(page.getByRole("button", { name: "Previous" })).toBeEnabled();
  await page.reload();
  await expect(pages).toContainText(/Page 2 of/);
  expect(await gameLinks(page).first().getAttribute("href")).not.toBe(firstGame);

  await page.getByRole("button", { name: "Last page" }).click();
  const lastPage = Number((await pages.textContent())?.match(/of (\d+)/)?.[1]);
  expect(lastPage).toBeGreaterThan(2);
  await expect(page).toHaveURL(new RegExp(`page=${lastPage}$`));
  await expect(page.getByRole("button", { name: "Next" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Last page" })).toBeDisabled();

  await page.getByRole("button", { name: "First page" }).click();
  await expect(page).not.toHaveURL(/page=/);
  await expect(pages).toContainText(/Page 1 of/);
  expect(await gameLinks(page).first().getAttribute("href")).toBe(firstGame);
});

test("sorting changes the order and the address", async ({ page }) => {
  await page.goto("/");

  await page.getByLabel("Sort").selectOption({ label: "Name A–Z" });

  await expect(page).toHaveURL(/sort_by=name&sort_order=asc/);
});

test("a game page shows the facts and similar games, and a link leads to another game", async ({
  page,
}) => {
  await page.goto("/games/1");

  await expect(page.getByRole("heading", { level: 1 })).toContainText("Brass");
  await expect(page.getByText("Players", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "If you like this" })).toBeVisible();
  const similar = page.locator('section[aria-labelledby="similar-heading"] a[href^="/games/"]');
  await expect(similar.first()).toBeVisible();

  await similar.first().click();
  await expect(page).toHaveURL(/\/games\/(?!1$)\d+$/);
});

test("a mechanic on a game page leads to the catalog filtered by it", async ({ page }) => {
  await page.goto("/games/1");

  await page.getByRole("link", { name: "Hand Management" }).click();

  await expect(page).toHaveURL(/mechanics=Hand\+Management/);
  await expect(page.getByRole("button", { name: "Remove filter: Hand Management" })).toBeVisible();
});

test("a game that does not exist says so", async ({ page }) => {
  await page.goto("/games/99999999");
  await expect(page.getByRole("heading", { name: "Game not found" })).toBeVisible();

  await page.goto("/games/abc");
  await expect(page.getByRole("heading", { name: "Game not found" })).toBeVisible();
});

test("the screens break no rule of the content security policy", async ({ page }) => {
  const violations: string[] = [];
  page.on("console", (message) => {
    if (/Content Security Policy|Refused to/i.test(message.text())) violations.push(message.text());
  });

  await page.goto("/");
  await page.getByRole("button", { name: "Filters" }).click();
  await expect(page.getByRole("dialog", { name: "Filters" })).toBeVisible();
  await page.keyboard.press("Escape");
  await page.goto("/games/1");
  await expect(page.getByRole("heading", { name: "If you like this" })).toBeVisible();

  expect(violations).toEqual([]);
});

for (const theme of ["light", "dark"] as const) {
  test(`the catalog, its filters window and a game have no accessibility violations (${theme}) @phone`, async ({
    page,
  }) => {
    await page.addInitScript((chosen) => localStorage.setItem("theme", chosen), theme);
    const check = async (where: string) => {
      const result = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
        .analyze();
      expect(result.violations, `${where} in the ${theme} theme`).toEqual([]);
    };

    await page.goto("/");
    await expect(gameLinks(page)).toHaveCount(24);
    await check("the catalog");

    await page.getByRole("button", { name: "Filters" }).click();
    await expect(page.getByRole("checkbox").first()).toBeVisible();
    await check("the filters window");
    await page.keyboard.press("Escape");

    await page.goto("/games/1");
    await expect(page.getByRole("heading", { name: "If you like this" })).toBeVisible();
    await expect(
      page.locator('section[aria-labelledby="similar-heading"] a[href^="/games/"]').first(),
    ).toBeVisible();
    await check("a game");
  });
}
