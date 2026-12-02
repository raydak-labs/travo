import { expect, test as setup } from '@playwright/test';

const AUTH_STATE = 'test-results/auth.json';

setup('sign in to mock daemon', async ({ page }) => {
  await page.goto('/#/login');
  await page.locator('#login-password').fill('mock-password');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.locator('main h1')).toHaveText('Dashboard');
  await page.context().storageState({ path: AUTH_STATE });
});
