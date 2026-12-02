import { expect, type Page, test } from '@playwright/test';

const PASSWORD = 'e2e-password-1';

async function logOut(page: Page) {
  await page.locator('header button[aria-label="Open menu"]').click();
  await page.getByRole('menuitem', { name: 'Log out' }).click();
}

test('first-run setup, auth transitions, returnTo, deep links, legacy paths and ?connect', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto('/#/');

  await expect(page).toHaveURL(/#\/setup$/);
  await expect(page.locator('#setup-password')).toBeVisible();
  await page.locator('#setup-password').fill(PASSWORD);
  await page.locator('#setup-confirm').fill(PASSWORD);
  await page.locator('form button[type="submit"]').click();

  await expect(page).toHaveURL(/#\/?$/);
  await expect(page.locator('main h1')).toHaveText('Dashboard');

  await page.reload();
  await expect(page).toHaveURL(/#\/?$/);
  await expect(page.locator('main h1')).toHaveText('Dashboard');

  await logOut(page);
  await expect(page).toHaveURL(/#\/login$/);
  await expect(page.locator('#login-password')).toBeVisible();

  await page.locator('#login-password').fill('wrong-password');
  await page.locator('form button[type="submit"]').click();
  await expect(page.locator('#login-password-error')).toHaveText('Incorrect password.');

  await page.locator('#login-password').fill(PASSWORD);
  await page.locator('form button[type="submit"]').click();
  await expect(page).toHaveURL(/#\/?$/);
  await expect(page.locator('main h1')).toHaveText('Dashboard');

  // returnTo: a logged-out visit to #/system returns there after login, not to the dashboard.
  await logOut(page);
  await expect(page).toHaveURL(/#\/login$/);
  await page.goto('/#/system');
  await expect(page).toHaveURL(/#\/login$/);
  await expect(page.locator('#login-password')).toBeVisible();
  await page.locator('#login-password').fill(PASSWORD);
  await page.locator('form button[type="submit"]').click();
  await expect(page).toHaveURL(/#\/system$/);

  // Signed in: deep links, reload, legacy paths, unknown paths and ?connect.
  await page.goto('/#/vpn/wireguard');
  await expect(page.locator('main h1')).toHaveText('WireGuard');
  await expect(page.locator('nav a[aria-current="page"]')).toHaveText('WireGuard');

  await page.reload();
  await expect(page).toHaveURL(/#\/vpn\/wireguard$/);
  await expect(page.locator('main h1')).toHaveText('WireGuard');

  await page.goto('/#/network/wan');
  await expect(page).toHaveURL(/#\/network\/wan$/);
  await expect(page.locator('main h1')).toHaveText('Internet');
  await expect(page.locator('nav a[aria-current="page"]')).toHaveText('Internet');

  await page.goto('/#/nope');
  await expect(page).toHaveURL(/#\/nope$/);
  await expect(page.locator('main h1')).toHaveText('Dashboard');

  await page.goto('/#/internet?connect');
  await expect(page).toHaveURL(/#\/internet$/);
  await expect(page.getByRole('dialog')).toContainText('Connect to WiFi');
});
