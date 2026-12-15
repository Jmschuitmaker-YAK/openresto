import { expect, test } from "@playwright/test";

// Route fixtures must see every request, including WebKit's first navigation.
test.use({ serviceWorkers: "block" });

// Keep the shared multi-location seed intact while exercising a single venue.
for (const guestsSelectSeating of [false, true]) {
  test(`one location opens the booking drawer with guest seating ${guestsSelectSeating ? "enabled" : "disabled"}`, async ({
    page,
  }) => {
    await page.route("**/api/restaurants", async (route) => {
      const response = await route.fetch();
      const [restaurant] = await response.json();
      await route.fulfill({ json: [{ ...restaurant, guestsSelectSeating }] });
    });

    await page.goto("/locations");
    const drawer = page.getByTestId("booking-drawer");
    await expect(drawer).toBeVisible();
    const seating = drawer.getByTestId("seating-disclosure-toggle");
    if (guestsSelectSeating) await expect(seating).toBeVisible();
    else await expect(seating).toHaveCount(0);

    await drawer.getByTestId("booking-drawer-close").click();
    await expect(drawer).toBeHidden();
    await expect(page.getByTestId("locations-filter-bar")).toBeVisible();
  });
}

test("social, privacy and admin links fit a narrow guest footer", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 720 });
  await page.route("**/api/brand", async (route) => {
    const brand = await (await route.fetch()).json();
    await route.fulfill({ json: { ...brand, privacyPolicyUrl: "https://example.org/privacy" } });
  });
  await page.route("**/api/social-links", (route) =>
    route.fulfill({
      json: ["Instagram", "Facebook"].map((label, id) => ({
        id,
        label,
        iconKey: `logo-${label.toLowerCase()}`,
        url: `https://example.org/${id}`,
      })),
    })
  );
  await page.goto("/");
  const links = page.getByTestId("footer-links").getByRole("link");
  await expect(links).toHaveCount(4);
  for (const link of await links.all()) {
    await expect(link).toBeVisible();
    const bounds = await link.boundingBox();
    expect(bounds!.x).toBeGreaterThanOrEqual(0);
    expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(320);
  }
});
