import { expect, test } from '@playwright/test';
import { watchProblems } from './helpers';

test.use({ storageState: { cookies: [], origins: [] } });

test('daemon-served UI has no CSP violations or script exceptions and runs inline theme boot', async ({
  page,
}) => {
  const problems = await watchProblems(page);
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto('/#/login');
  await expect(page.locator('#login-password')).toBeVisible();
  await page.waitForTimeout(300);

  const theme = await page.evaluate(() => document.documentElement.getAttribute('data-theme'));
  expect(['light', 'dark']).toContain(theme);
  expect(problems, 'no CSP violations or exceptions').toEqual([]);
});
