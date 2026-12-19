import AxeBuilder from "@axe-core/playwright";
import { expect, test, type BrowserContext, type Page } from "@playwright/test";
import { putOnOwnedShelf, registerNewAccount } from "./helpers";

test("a guest on a game page is asked to sign in", async ({ page }) => {
  await page.goto("/games/1");

  await expect(page.getByText("to add this game to your shelf")).toBeVisible();
  await expect(page.getByRole("button", { name: "Add to owned" })).toHaveCount(0);
});

// One account for the tests below, which build on each other (the registration limit is 10 a minute).
test.describe.serial("a signed-in person and their shelf", () => {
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

  test("a new account has an empty shelf @phone", async () => {
    await page.goto("/shelf");

    await expect(page.getByText("No games on your shelf yet.")).toBeVisible();
  });

  test("a game is put on the shelf with a rating and notes @phone", async () => {
    await page.goto("/games/1");
    await page.getByRole("button", { name: "Add to owned" }).click();
    const editor = page.getByRole("dialog", { name: "Add to shelf" });
    await editor.getByRole("button", { name: "Rate 9 out of 10" }).click();
    await editor.getByLabel("Notes").fill("Best with four");
    await editor.getByRole("button", { name: "Save" }).click();
    await expect(editor).toBeHidden();
    await expect(page.getByText("Owned · your rating 9/10")).toBeVisible();

    await page.goto("/shelf");
    await expect(page.getByRole("link", { name: /Owned \(1\)/ })).toBeVisible();
    await expect(page.locator("li p", { hasText: "Best with four" })).toBeVisible();
    await expect(page.locator("li p", { hasText: "Owned · your rating 9/10" })).toBeVisible();
  });

  test("the shelf is sorted by rating and by name, and keeps the order between sections @phone", async () => {
    await putOnOwnedShelf(page, 2, 5); // the first game has 9
    await page.goto("/shelf");
    const names = () => page.locator("li h3").allTextContents();
    const brass = "Brass: Birmingham";
    const arkNova = "Ark Nova";
    await expect.poll(names).toEqual([arkNova, brass]); // recently added is the default

    await page.getByLabel("Sort").selectOption("rating_desc");
    await expect(page).toHaveURL(/sort=rating_desc/);
    await expect.poll(names).toEqual([brass, arkNova]);

    await page.getByLabel("Sort").selectOption("rating_asc");
    await expect.poll(names).toEqual([arkNova, brass]);

    await page.getByLabel("Sort").selectOption("name_asc");
    await expect.poll(names).toEqual([arkNova, brass]); // "Ark" comes before "Brass"

    await page.getByRole("link", { name: /Wishlist/ }).click();
    await expect(page).toHaveURL(/sort=name_asc/);
    await page.getByRole("link", { name: /Owned/ }).click();
    await expect(page.getByLabel("Sort")).toHaveValue("name_asc");

    await page.getByRole("button", { name: /Edit Ark Nova on your shelf/ }).click();
    await page
      .getByRole("dialog", { name: "Edit shelf entry" })
      .getByRole("button", { name: "Remove" })
      .click();
    await expect.poll(names).toEqual([brass]);
  });

  test("the shelf and its editor have no accessibility violations @phone", async () => {
    for (const theme of ["light", "dark"] as const) {
      await page.evaluate((chosen) => localStorage.setItem("theme", chosen), theme);
      await page.goto("/shelf");
      await expect(
        page.getByRole("button", { name: /Edit Brass: Birmingham on your shelf/ }),
      ).toBeVisible();
      const check = async (where: string) => {
        const result = await new AxeBuilder({ page })
          .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
          .analyze();
        expect(result.violations, `${where} in the ${theme} theme`).toEqual([]);
      };
      await check("the shelf");

      await page.getByRole("button", { name: /Edit Brass: Birmingham on your shelf/ }).click();
      await expect(page.getByRole("dialog", { name: "Edit shelf entry" })).toBeVisible();
      await check("the editor");
      await page.keyboard.press("Escape");
    }
  });

  test("a game is moved to the wishlist, loses its rating, and is taken off @phone", async () => {
    await page.goto("/shelf");
    await page.getByRole("button", { name: /Edit Brass: Birmingham on your shelf/ }).click();
    const editor = page.getByRole("dialog", { name: "Edit shelf entry" });
    await editor.getByRole("button", { name: "Wishlist", exact: true }).click();
    await editor.getByRole("button", { name: "No rating" }).click();
    await editor.getByRole("button", { name: "Save" }).click();
    await expect(editor).toBeHidden();

    await expect(page.getByText("No games on your shelf yet.")).toBeVisible();
    await page.getByRole("link", { name: /Wishlist \(1\)/ }).click();
    await expect(page).toHaveURL(/section=wishlist/);
    await expect(page.locator("li p", { hasText: /^Wishlisted$/ })).toBeVisible();

    await page.getByRole("button", { name: /Edit Brass: Birmingham on your shelf/ }).click();
    await page
      .getByRole("dialog", { name: "Edit shelf entry" })
      .getByRole("button", { name: "Remove" })
      .click();
    await expect(page.getByText("Your wishlist is empty.")).toBeVisible();
  });

  test("the next person on the browser does not see the shelf of the one before", async () => {
    await page.goto("/games/2");
    await page.getByRole("button", { name: "Add to wishlist" }).click();
    await page
      .getByRole("dialog", { name: "Add to shelf" })
      .getByRole("button", { name: "Save" })
      .click();
    await expect(page.getByText(/^Wishlisted$/)).toBeVisible();
    await page.getByRole("button", { name: "Sign out" }).click();
    await expect(page.getByRole("banner").getByRole("link", { name: "Sign in" })).toBeVisible();

    await registerNewAccount(page);
    await page.goto("/games/2");

    await expect(page.getByRole("button", { name: "Add to owned" })).toBeVisible();
  });
});
