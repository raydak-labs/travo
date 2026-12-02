import { expect, type Page } from '@playwright/test';

export type Scheme = 'light' | 'dark';

export interface Viewport {
  width: number;
  height: number;
}

/**
 * Collects uncaught page exceptions and Content Security Policy violations.
 * Call before navigating; inspect the returned array after the flow finishes.
 */
export async function watchProblems(page: Page): Promise<string[]> {
  const problems: string[] = [];
  page.on('pageerror', (err) => {
    problems.push(`exception: ${err.message}`);
  });
  page.on('console', (msg) => {
    if (msg.type() === 'error' && msg.text().includes('Content Security Policy')) {
      problems.push(`CSP violation: ${msg.text()}`);
    }
  });
  await page.addInitScript(() => {
    window.addEventListener('securitypolicyviolation', (ev) => {
      console.error(
        `Content Security Policy violation: ${ev.violatedDirective} (${ev.blockedURI})`,
      );
    });
  });
  return problems;
}

/**
 * Navigates to a hash route with a fresh SvelteKit boot under the requested viewport and theme.
 */
export async function openRoute(
  page: Page,
  route: string,
  opts: Viewport & { scheme: Scheme },
): Promise<void> {
  await page.setViewportSize({ width: opts.width, height: opts.height });
  await page.emulateMedia({ colorScheme: opts.scheme });
  const url = route.startsWith('#') ? `/${route}` : `/#${route}`;
  if (page.url().startsWith('http')) {
    await page.evaluate((s) => localStorage.setItem('theme', s), opts.scheme);
    await page.goto('about:blank');
    await page.goto(url);
  } else {
    await page.goto(url);
    const current = await page.evaluate((s) => {
      const cur = document.documentElement.getAttribute('data-theme');
      localStorage.setItem('theme', s);
      return cur;
    }, opts.scheme);
    if (current !== opts.scheme) {
      await page.goto('about:blank');
      await page.goto(url);
    }
  }
  await page.locator('#app > :not(script)').first().waitFor({ state: 'attached' });
  await expect(page.locator('[aria-busy="true"]')).toHaveCount(0);
}

/** Asserts that neither the document nor main/dialog containers overflow horizontally. */
export async function expectNoHorizontalOverflow(page: Page): Promise<void> {
  const ok = await page.evaluate(
    () =>
      document.documentElement.scrollWidth <= window.innerWidth &&
      [...document.querySelectorAll('main,[role="dialog"]')].every(
        (el) => el.scrollWidth <= el.clientWidth + 1,
      ),
  );
  expect(ok, 'no horizontal overflow').toBe(true);
}
