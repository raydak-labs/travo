import AxeBuilder from '@axe-core/playwright';
import { expect, type Page, test } from '@playwright/test';
import { ROUTE_LIST } from '../src/lib/router';
import { openRoute, type Scheme } from './helpers';

const WCAG_TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'];
const SCHEMES: readonly Scheme[] = ['light', 'dark'];
const SIGNED_OUT_ROUTES = new Set<string>(['/login', '/setup']);
const SIGNED_IN_ROUTES = ROUTE_LIST.filter((r) => !SIGNED_OUT_ROUTES.has(r));

async function expectNoViolations(page: Page, context: string) {
  const results = await new AxeBuilder({ page }).withTags(WCAG_TAGS).analyze();
  const summary = results.violations.map((v) => ({
    id: v.id,
    impact: v.impact,
    help: v.help,
    nodes: v.nodes.map((n) => ({
      target: n.target,
      html: n.html.slice(0, 140),
      failureSummary: n.failureSummary,
    })),
  }));
  expect(summary, `axe violations on ${context}`).toEqual([]);
}

test.describe('accessibility (WCAG 2.1 A/AA) — signed-out routes', () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  for (const scheme of SCHEMES) {
    test(`/login (${scheme})`, async ({ page }) => {
      await openRoute(page, '/login', { width: 1280, height: 800, scheme });
      await expect(page.locator('#login-password')).toBeVisible();
      await expectNoViolations(page, `/login (${scheme})`);
    });

    test(`/setup (${scheme})`, async ({ page }) => {
      await page.route('**/api/v1/setup', (route) => {
        if (route.request().method() !== 'GET') return route.continue();
        return route.fulfill({ json: { password_set: false } });
      });
      await openRoute(page, '/setup', { width: 1280, height: 800, scheme });
      await expect(page.locator('#setup-password')).toBeVisible();
      await expectNoViolations(page, `/setup (${scheme})`);
    });
  }
});

test.describe('accessibility (WCAG 2.1 A/AA) — signed-in routes', () => {
  for (const route of SIGNED_IN_ROUTES) {
    for (const scheme of SCHEMES) {
      test(`${route} (${scheme})`, async ({ page }) => {
        await openRoute(page, route, { width: 1280, height: 800, scheme });
        await expectNoViolations(page, `${route} (${scheme})`);
      });
    }
  }
});
