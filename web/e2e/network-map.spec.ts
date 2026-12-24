import { expect, test } from '@playwright/test';
import { openRoute } from './helpers';

// The narrowest map (one column), the narrowest beside the VPN column, and a wide one.
for (const width of [1024, 1264, 1280, 1440]) {
  test(`network map names are not cut off at ${width}px`, async ({ page }) => {
    await openRoute(page, '/', { width, height: 800, scheme: 'dark' });
    const names = page.locator('[data-part="sources"] a .truncate');
    await expect(names.first()).toBeVisible();
    const cut = await names.evaluateAll((els) =>
      els.filter((e) => e.scrollWidth > e.clientWidth).map((e) => e.textContent),
    );
    expect(cut).toEqual([]);
  });
}
