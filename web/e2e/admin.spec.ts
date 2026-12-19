import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { registerNewAccount } from "./helpers";

const adminPassword = process.env.E2E_ADMIN_PASSWORD;

test.describe("an admin", () => {
  test.skip(!adminPassword, "set E2E_ADMIN_PASSWORD (make web-e2e does it from .local/seed.env)");

  test("finds an account, gives it a role, archives and restores it @phone", async ({
    page,
    browser,
  }, testInfo) => {
    // a new account to work on: the demo accounts are shared and must not be changed
    const victimContext = await browser.newContext(testInfo.project.use);
    const victimUsername = await registerNewAccount(await victimContext.newPage());
    await victimContext.close();

    await page.goto("/login");
    await page.getByLabel("Username").fill("admin");
    await page.getByLabel("Password").fill(adminPassword ?? "");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();

    await page.getByRole("link", { name: "Admin" }).click();
    await expect(page.getByRole("heading", { name: "Accounts" })).toBeVisible();

    await page.getByLabel("Username contains").fill(victimUsername);
    await expect(page).toHaveURL(/username_contains=/);
    await expect(page.getByText("1 accounts")).toBeVisible();
    await expect(page.getByText(`@${victimUsername}`)).toBeVisible();

    await page.getByRole("button", { name: `Manage @${victimUsername}` }).click();
    const dialog = page.getByRole("dialog", { name: "Manage account" });
    await dialog.getByRole("button", { name: "admin", exact: true }).click();
    await dialog.getByRole("button", { name: "Set role" }).click();
    await expect(dialog).toBeHidden();

    await page.getByRole("button", { name: `Manage @${victimUsername}` }).click();
    await dialog.getByRole("button", { name: "Archive account" }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByText(/· archived/)).toBeVisible();

    await page.getByRole("combobox", { name: "Status" }).selectOption("archived");
    await expect(page).toHaveURL(/is_active=false/);
    await expect(page.getByText(`@${victimUsername}`)).toBeVisible();

    await page.getByRole("button", { name: `Manage @${victimUsername}` }).click();
    await dialog.getByRole("button", { name: "Restore account" }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByText("No accounts match.")).toBeVisible();
  });

  test("cannot change their own account @phone", async ({ page }) => {
    await page.goto("/login");
    await page.getByLabel("Username").fill("admin");
    await page.getByLabel("Password").fill(adminPassword ?? "");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();

    await page.goto("/admin/users?username_contains=admin");
    await expect(page.getByText("(you)")).toBeVisible();
    await expect(page.getByRole("button", { name: "Manage @admin" })).toBeDisabled();
  });

  test("the account list and its window have no accessibility violations @phone", async ({
    page,
  }) => {
    for (const theme of ["light", "dark"] as const) {
      await page.addInitScript((chosen) => localStorage.setItem("theme", chosen), theme);
      await page.goto("/login");
      await page.evaluate((chosen) => localStorage.setItem("theme", chosen), theme);
      await page.getByLabel("Username").fill("admin");
      await page.getByLabel("Password").fill(adminPassword ?? "");
      await page.getByRole("button", { name: "Sign in", exact: true }).click();
      await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
      await page.goto("/admin/users");
      await expect(page.getByText(/accounts$/)).toBeVisible();

      const check = async (where: string) => {
        const result = await new AxeBuilder({ page })
          .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
          .analyze();
        expect(result.violations, `${where} in the ${theme} theme`).toEqual([]);
      };
      await check("the list");
      await page
        .getByRole("button", { name: /^Manage @/ })
        .first()
        .click();
      await expect(page.getByRole("dialog", { name: "Manage account" })).toBeVisible();
      await check("the window");
      await page.keyboard.press("Escape");
      await page.getByRole("button", { name: "Sign out" }).click();
      await expect(page.getByRole("banner").getByRole("link", { name: "Sign in" })).toBeVisible();
    }
  });
});
