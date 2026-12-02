import { expect, type Page, test } from '@playwright/test';
import { expectNoHorizontalOverflow, openRoute, type Scheme } from './helpers';

interface SeamState {
  calls: { path: string; method: string; ack?: boolean }[];
  txnState: string;
  updateState: string;
  disconnectRefuse: boolean;
  disconnectState: string | undefined;
  disconnectNoUplink: boolean;
  confirmLost: boolean;
  transactionGone: boolean;
}

async function installSeams(page: Page): Promise<SeamState> {
  const state: SeamState = {
    calls: [],
    txnState: 'pending',
    updateState: 'idle',
    disconnectRefuse: false,
    disconnectState: undefined,
    disconnectNoUplink: false,
    confirmLost: false,
    transactionGone: false,
  };

  await page.route('**/api/v1/**', async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const method = request.method();
    const call: { path: string; method: string; ack?: boolean } = { path, method };
    state.calls.push(call);

    const transaction = () => ({
      id: '1234567890abcdef',
      configs: ['wireless'],
      started: '2026-11-13T22:47:16Z',
      summary: 'UI test',
      state: state.txnState,
      window_seconds: 60,
    });

    if (path === '/api/v1/wifi/uplink/disconnect') {
      let ack = false;
      try {
        const body = request.postDataJSON() as { acknowledge_lockout?: boolean } | null;
        ack = body?.acknowledge_lockout === true;
      } catch {
        ack = false;
      }
      call.ack = ack;
      if (state.disconnectNoUplink) {
        return route.fulfill({
          status: 409,
          json: { error: 'No uplink is configured', code: 'wifi_no_uplink' },
        });
      }
      if (!ack && state.disconnectRefuse) {
        return route.fulfill({
          status: 409,
          json: { error: 'Change would disconnect the caller', code: 'wifi_lockout_risk' },
        });
      }
      state.txnState = state.disconnectState ?? 'pending';
      return route.fulfill({ status: 202, json: transaction() });
    }

    if (path === '/api/v1/wifi/join' || path === '/api/v1/vpn/tunnel') {
      state.txnState = 'pending';
      return route.fulfill({ status: 200, json: transaction() });
    }

    if (state.confirmLost && path.endsWith('/confirm')) {
      state.transactionGone = true;
      return route.abort('failed');
    }

    if (state.transactionGone && path.startsWith('/api/v1/transactions/')) {
      return route.fulfill({ status: 404, json: { code: 'transaction_not_found' } });
    }

    if (path.startsWith('/api/v1/transactions/')) {
      if (path.endsWith('/confirm')) state.txnState = 'confirmed';
      if (path.endsWith('/rollback')) state.txnState = 'rolled_back';
      return route.fulfill({ status: 200, json: transaction() });
    }

    if (path === '/api/v1/vpn/profiles' && method === 'GET') {
      return route.fulfill({
        status: 200,
        json: {
          profiles: [{ id: 'test', name: 'Test profile' }],
          selected_id: 'test',
        },
      });
    }

    if (path === '/api/v1/system/update/check') {
      return route.fulfill({
        status: 200,
        json: {
          status: 'available',
          running_version: '0.1.0',
          latest_version: '0.1.1',
          checked_at: null,
        },
      });
    }

    if (path === '/api/v1/system/update/stage') {
      return route.fulfill({ status: 200, json: { status: 'verified', version: '0.1.1' } });
    }

    if (path === '/api/v1/system/update/apply') {
      if (method === 'POST') state.updateState = 'succeeded';
      return route.fulfill({
        status: 200,
        json: { state: state.updateState, version: '0.1.1' },
      });
    }

    if (path === '/api/v1/system/reboot') {
      return route.fulfill({
        status: 409,
        json: { error: 'Pending', code: 'transaction_pending' },
      });
    }

    return route.continue();
  });

  return state;
}

function writeCount(state: SeamState, path: string): number {
  return state.calls.filter((c) => c.path === path && c.method === 'POST').length;
}

function summaryReads(state: SeamState): number {
  return state.calls.filter((c) => c.path === '/api/v1/wifi' && c.method === 'GET').length;
}

async function activateByText(page: Page, text: string, key: 'Enter' | ' ' = 'Enter') {
  const openDialog = page.locator(
    '[role="dialog"]:not([data-state="closed"]), [role="alertdialog"]:not([data-state="closed"])',
  );
  const hasDialog = (await openDialog.count()) > 0;
  const scope = hasDialog ? openDialog.first() : page;
  if (hasDialog) {
    // Wait for bits-ui open autofocus to move focus into the dialog before focusing the target.
    await expect
      .poll(() =>
        page.evaluate(() => {
          const dialog = document.querySelector(
            '[role="dialog"]:not([data-state="closed"]), [role="alertdialog"]:not([data-state="closed"])',
          );
          return dialog ? dialog.contains(document.activeElement) : false;
        }),
      )
      .toBe(true);
  }
  const target = scope.getByRole('button', { name: text, exact: true }).first();
  await target.focus();
  await expect(target).toBeFocused();
  await page.keyboard.press(key);
}

async function reopenJoinNeighbor2(page: Page) {
  await page.keyboard.press('Enter');
  const joinBtn = page.locator('[role="dialog"] [aria-label="Join Neighbor2"]');
  await expect(joinBtn).toBeVisible();
  await joinBtn.click();
  await expect(page.locator('[role="dialog"] input')).toBeVisible();
}

async function openRestartConfirm(page: Page) {
  const trigger = page.locator('header button[aria-label="Open menu"]');
  await expect(trigger).toBeVisible();
  await trigger.focus();
  await page.keyboard.press('Enter');
  await expect(page.locator('[data-slot="dropdown-menu-content"]')).toBeVisible();
  const isOnRestart = () =>
    page.evaluate(
      () =>
        !!document.activeElement?.matches('[data-slot="dropdown-menu-item"]') &&
        (document.activeElement.textContent?.includes('Restart router') ?? false),
    );
  for (let i = 0; i < 10 && !(await isOnRestart()); i++) {
    await page.keyboard.press('ArrowDown');
  }
  expect(await isOnRestart(), 'Restart router is reachable from the keyboard').toBe(true);
  await page.keyboard.press('Enter');
  await expect(page.getByRole('alertdialog')).toBeVisible();
}

for (const width of [390, 1280] as const) {
  for (const scheme of ['light', 'dark'] as const satisfies readonly Scheme[]) {
    test.describe(`components (${width}px ${scheme})`, () => {
      test('wifi join dialog keyboard/focus/secret hygiene and mobile drawer', async ({ page }) => {
        const state = await installSeams(page);
        await openRoute(page, '/', { width, height: 844, scheme });

        await page.locator('a[href="#/internet?connect"]:not(nav a)').click();
        await expect(page).toHaveURL(/#\/internet$/);
        await expect(page.locator('[role="dialog"] [aria-label="Join Neighbor2"]')).toBeVisible();

        await page.keyboard.press('Escape');
        await expect(page.getByRole('dialog')).toHaveCount(0);

        await activateByText(page, 'Connect to WiFi', ' ');
        await expect(
          page.getByRole('dialog').getByRole('button', { name: 'Scan', exact: true }),
        ).toBeEnabled();
        await activateByText(page, 'Scan', ' ');
        await expect(page.locator('[role="dialog"] [aria-label="Join Neighbor2"]')).toBeVisible();
        await expect(
          page.getByRole('dialog').getByRole('button', { name: 'Scan', exact: true }),
        ).toBeEnabled();

        await page.locator('[aria-label="Join Neighbor2"]').click();
        const input = page.locator('[role="dialog"] input');
        await expect(input).toBeVisible();
        await expect(input, 'join autofocus').toBeFocused();
        expect(writeCount(state, '/api/v1/wifi/join'), 'opening join does not write').toBe(0);
        await expect(input).toHaveAttribute('minlength', '8');
        await expect(input).toHaveAttribute('maxlength', '63');

        await page.keyboard.press('Tab');
        expect(
          await page.evaluate(() => document.activeElement?.textContent?.trim()),
          'join Tab order',
        ).toBe('Cancel');
        await page.keyboard.press('Tab');
        await page.keyboard.press('Tab');
        await page.keyboard.press('Tab');
        await expect(input, 'join focus trap').toBeFocused();
        expect(
          await page.evaluate(() =>
            document.activeElement ? getComputedStyle(document.activeElement).outlineStyle : 'none',
          ),
          'visible keyboard focus',
        ).not.toBe('none');

        await input.fill('short');
        await activateByText(page, 'Join');
        expect(writeCount(state, '/api/v1/wifi/join'), 'invalid key does not submit').toBe(0);

        await page.keyboard.press('Escape');
        await expect(page.getByRole('dialog')).toHaveCount(0);
        expect(
          await page.evaluate(() => document.activeElement?.textContent?.trim()),
          'Escape restores Connect to WiFi trigger',
        ).toBe('Connect to WiFi');

        await reopenJoinNeighbor2(page);
        await expect(input, 'Escape cleared secret').toHaveValue('');

        await input.fill('test-password');
        await activateByText(page, 'Cancel', ' ');
        await expect(page.getByRole('dialog')).toHaveCount(0);
        expect(
          await page.evaluate(() => document.activeElement?.textContent?.trim()),
          'Cancel restores Connect to WiFi trigger',
        ).toBe('Connect to WiFi');

        await reopenJoinNeighbor2(page);
        await expect(input, 'Cancel cleared secret').toHaveValue('');

        await input.fill('test-password');
        await page.keyboard.press('Enter');
        await expect.poll(() => writeCount(state, '/api/v1/wifi/join')).toBe(1);
        await expect(page.getByRole('dialog')).toHaveCount(0);
        await expect(page.locator('body')).toContainText('Keep this change?');
        await activateByText(page, 'Keep change');
        await expect(page.locator('body')).toContainText('Change confirmed');
        await expectNoHorizontalOverflow(page);

        await page.goBack();
        await expect(page).toHaveURL(/#\/$/);
        await expect(page.locator('a[href="#/internet?connect"]:not(nav a)')).toBeVisible();

        if (width === 390) {
          await page.locator('[aria-controls="sidebar"]').click();
          await expect(page.locator('[data-slot="sheet-content"]')).toBeVisible();
          expect(
            await page.evaluate(() => {
              const id = document
                .querySelector('[aria-controls="sidebar"]')
                ?.getAttribute('aria-controls');
              return id ? document.getElementById(id)?.getAttribute('role') : null;
            }),
            'Menu controls the open drawer',
          ).toBe('dialog');
          expect(
            await page.evaluate(() => document.activeElement?.hasAttribute('data-dialog-close')),
            'drawer focuses Close',
          ).toBe(true);
          await page.keyboard.press('Tab');
          expect(
            await page.evaluate(() => document.activeElement?.getAttribute('href')),
            'drawer focus wraps to first nav link',
          ).toBe('#/');
          await page.keyboard.press('Shift+Tab');
          expect(
            await page.evaluate(() => document.activeElement?.hasAttribute('data-dialog-close')),
            'drawer reverse Tab traps focus',
          ).toBe(true);
          await page.keyboard.press('Escape');
          await expect(page.getByRole('dialog')).toHaveCount(0);
          expect(
            await page.evaluate(() => document.activeElement?.getAttribute('aria-controls')),
            'drawer restores Menu',
          ).toBe('sidebar');

          for (const href of ['#/', '#/internet']) {
            await page.locator('[aria-controls="sidebar"]').click();
            const link = page.locator(`[data-slot="sheet-content"] a[href="${href}"]`);
            await expect(link).toBeVisible();
            await link.click();
            await expect(page).toHaveURL(new RegExp(`${href.replace('/', '\\/')}$`));
            await expect(page.getByRole('dialog')).toHaveCount(0);
          }

          await page.evaluate(() => {
            const a = document.createElement('a');
            a.href = '#/internet?connect';
            document.body.append(a);
            a.click();
            a.remove();
          });
          await expect(page).toHaveURL(/#\/internet$/);
          await expect(page.getByRole('dialog')).toBeVisible();
          await page.keyboard.press('Escape');
          await expect(page.getByRole('dialog')).toHaveCount(0);
        }
      });

      test('system restart, firmware update apply, VPN profile validation and tunnel toggle', async ({
        page,
      }) => {
        const state = await installSeams(page);

        await openRoute(page, '/system', { width, height: 844, scheme });
        await openRestartConfirm(page);
        expect(
          writeCount(state, '/api/v1/system/reboot'),
          'reboot confirmation does not write',
        ).toBe(0);
        await activateByText(page, 'Cancel');
        await expect(page.getByRole('alertdialog')).toHaveCount(0);
        expect(writeCount(state, '/api/v1/system/reboot'), 'reboot Cancel does not write').toBe(0);

        await openRestartConfirm(page);
        await activateByText(page, 'Restart router');
        await expect(page.getByRole('alertdialog')).toHaveCount(0);
        await expect(page.locator('body')).toContainText(
          'Confirm or roll back the pending change first.',
        );
        expect(
          writeCount(state, '/api/v1/system/reboot'),
          'reboot submits only after confirmation',
        ).toBe(1);

        await openRoute(page, '/system/firmware', { width, height: 844, scheme });
        await expect(page.getByRole('button', { name: 'Apply update', exact: true })).toBeVisible();
        await activateByText(page, 'Apply update', ' ');
        await expect(page.getByRole('alertdialog')).toBeVisible();
        expect(
          writeCount(state, '/api/v1/system/update/apply'),
          'update confirmation does not write',
        ).toBe(0);
        await activateByText(page, 'Cancel');
        await expect(page.getByRole('alertdialog')).toHaveCount(0);
        expect(
          writeCount(state, '/api/v1/system/update/apply'),
          'update Cancel does not write',
        ).toBe(0);

        await activateByText(page, 'Apply update');
        await expect(page.getByRole('alertdialog')).toBeVisible();
        await activateByText(page, 'Apply update');
        await expect(page.getByRole('alertdialog')).toHaveCount(0);
        await expect(page.locator('body')).toContainText('Version 0.1.1 installed.');
        expect(
          writeCount(state, '/api/v1/system/update/apply'),
          'update submits exactly once',
        ).toBe(1);
        await expectNoHorizontalOverflow(page);

        await openRoute(page, '/vpn/wireguard', { width, height: 844, scheme });
        await expect(page.locator('main')).toContainText('Test profile');
        await activateByText(page, 'Add profile', ' ');
        const textarea = page.locator('[role="dialog"] textarea');
        await expect(textarea).toBeVisible();
        await expect(page.locator('[role="dialog"] button[type="submit"]')).toBeDisabled();
        expect(
          await textarea.evaluate((t: HTMLTextAreaElement) => t.required && t.spellcheck === false),
          'VPN textarea contract',
        ).toBe(true);
        await page.keyboard.press('Escape');
        await expect(page.getByRole('dialog')).toHaveCount(0);

        const toggleTunnel = async () => {
          const sw = page.locator('#wireguard-tunnel-switch');
          await expect(sw).toBeEnabled();
          await sw.focus();
          await page.keyboard.press(' ');
        };
        await toggleTunnel();
        await expect(page.locator('body')).toContainText('Keep this change?');
        await activateByText(page, 'Roll back', ' ');
        await expect(page.locator('body')).toContainText('Tunnel change rolled back.');
        await toggleTunnel();
        await expect(page.locator('body')).toContainText('Keep this change?');
        await activateByText(page, 'Keep change');
        await expect(page.locator('body')).toContainText('Tunnel change confirmed.');
        await expectNoHorizontalOverflow(page);
      });

      test('uplink disconnect confirmation, lockout override, rollback, lost confirm and no_uplink', async ({
        page,
      }) => {
        const state = await installSeams(page);
        const disconnectPath = '/api/v1/wifi/uplink/disconnect';

        await openRoute(page, '/internet', { width, height: 844, scheme });
        await expect(
          page.locator('main').getByRole('button', { name: 'Disconnect', exact: true }),
        ).toBeEnabled();

        const openDisconnectConfirm = async () => {
          await activateByText(page, 'Disconnect');
          await expect(page.locator('body')).toContainText('Disconnect the WiFi uplink?');
        };

        state.disconnectRefuse = true;
        state.disconnectState = undefined;
        await openDisconnectConfirm();
        expect(writeCount(state, disconnectPath), 'disconnect confirmation does not write').toBe(0);
        await activateByText(page, 'Cancel');
        await expect(page.getByRole('alertdialog')).toHaveCount(0);
        expect(writeCount(state, disconnectPath), 'cancelled disconnect does not write').toBe(0);

        await openDisconnectConfirm();
        await activateByText(page, 'Disconnect');
        await expect(page.locator('body')).toContainText('You may lose access to the router');
        expect(writeCount(state, disconnectPath)).toBe(1);
        expect(
          state.calls.findLast((c) => c.path === disconnectPath)?.ack,
          'disconnect first sends without acknowledge',
        ).toBe(false);

        await activateByText(page, 'Apply anyway');
        await expect(page.locator('body')).toContainText('Keep this change?');
        expect(writeCount(state, disconnectPath)).toBe(2);
        expect(
          state.calls.findLast((c) => c.path === disconnectPath)?.ack,
          'lockout override resends acknowledged',
        ).toBe(true);

        await activateByText(page, 'Keep change');
        await expect(page.locator('body')).toContainText('Change confirmed');

        // Already rolled-back disconnect still rereads uplink status.
        state.disconnectRefuse = false;
        state.disconnectState = 'rolled_back';
        let readsBefore = summaryReads(state);
        await openDisconnectConfirm();
        await activateByText(page, 'Disconnect');
        await expect.poll(() => writeCount(state, disconnectPath)).toBe(3);
        await expect(page.locator('body')).toContainText('Rolled back');
        await expect.poll(() => summaryReads(state)).toBeGreaterThan(readsBefore);

        // Lost confirm response ends in 404 read and still rereads uplink status.
        state.disconnectState = undefined;
        state.confirmLost = true;
        readsBefore = summaryReads(state);
        await openDisconnectConfirm();
        await activateByText(page, 'Disconnect');
        await expect(page.locator('body')).toContainText('Keep this change?');
        await activateByText(page, 'Keep change');
        await expect.poll(() => summaryReads(state)).toBeGreaterThan(readsBefore);
        state.confirmLost = false;
        state.transactionGone = false;

        // Refusal because uplink is already gone rereads uplink status.
        state.disconnectNoUplink = true;
        readsBefore = summaryReads(state);
        await openDisconnectConfirm();
        await activateByText(page, 'Disconnect');
        await expect(page.locator('body')).toContainText('Join an uplink first.');
        await expect.poll(() => summaryReads(state)).toBeGreaterThan(readsBefore);
        state.disconnectNoUplink = false;
        await expectNoHorizontalOverflow(page);
      });

      test('InfoTip opens named dialog via keyboard, restores focus on Escape, toggles on click', async ({
        page,
      }) => {
        await openRoute(page, '/services/adguard', { width, height: 844, scheme });
        const trigger = page.locator('button[aria-label^="More about"]').first();
        const content = page.locator('[data-slot="popover-content"]');
        await expect(trigger).toBeVisible();

        await trigger.focus();
        await page.keyboard.press('Enter');
        await expect(content).toBeVisible();
        await expect(content).toHaveAttribute('role', 'dialog');
        expect(await content.getAttribute('aria-label')).toBeTruthy();
        expect((await content.textContent())?.trim().length).toBeGreaterThan(0);

        await page.keyboard.press('Escape');
        await expect(content).toHaveCount(0);
        await expect(trigger, 'Escape returns focus to InfoTip trigger').toBeFocused();

        await trigger.click();
        await expect(content).toBeVisible();
        await expectNoHorizontalOverflow(page);
        await trigger.click();
        await expect(content).toHaveCount(0);
      });
    });
  }
}
