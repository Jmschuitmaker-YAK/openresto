import { test, expect } from "@playwright/test";

test.use({ serviceWorkers: "block" });

test("resolves the Dutch booking document language and title @smoke", async ({ page }) => {
  let releaseBrand!: () => void;
  const brandGate = new Promise<void>((resolve) => {
    releaseBrand = resolve;
  });
  await page.route("**/api/brand", async (route) => {
    await brandGate;
    await route.fulfill({ json: { appName: "Test Restaurant", defaultLocale: "nl" } });
  });

  try {
    await page.goto("/book", { waitUntil: "domcontentloaded" });
    // The static shell cannot know the restaurant locale until the brand responds.
    await expect(page.locator("html")).toHaveAttribute("lang", "");
  } finally {
    releaseBrand();
  }

  await expect(page).toHaveURL(/\/locations(?:\/|$)/);
  await expect(page.locator("html")).toHaveAttribute("lang", "nl");
  await expect(page).toHaveTitle(/^Locaties \| Test Restaurant$/);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "nl");
  await expect(page).toHaveTitle(/^Locaties \| Test Restaurant$/);
});
