import { expect, type Page } from "@playwright/test";

// The demo accounts are shared and must not be changed, so tests that change data register a new
// account. Each run leaves one or two accounts behind in the local database; `make db-reset` removes them.
export async function registerNewAccount(page: Page): Promise<string> {
  const username = `e2e.${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
  await page.goto("/register");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Display name").fill("E2E Tester");
  await page.getByLabel("Password").fill("e2e-password-1234");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
  return username;
}

export async function putOnOwnedShelf(page: Page, gameId: number, rating: number) {
  await page.goto(`/games/${gameId}`);
  await page.getByRole("button", { name: "Add to owned" }).click();
  const editor = page.getByRole("dialog", { name: "Add to shelf" });
  await editor.getByRole("button", { name: `Rate ${rating} out of 10` }).click();
  await editor.getByRole("button", { name: "Save" }).click();
  await expect(editor).toBeHidden();
  await expect(page.getByText(`Owned · your rating ${rating}/10`)).toBeVisible();
}
