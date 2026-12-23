import { expect, type Page } from '@playwright/test';

export interface SeamState {
  calls: { path: string; method: string; ack?: boolean }[];
  txnState: string;
  updateState: string;
  disconnectRefuse: boolean;
  disconnectState: string | undefined;
  disconnectNoUplink: boolean;
  confirmLost: boolean;
  joinState: string | undefined;
  transactionGone: boolean;
}

export async function installSeams(page: Page): Promise<SeamState> {
  const state: SeamState = {
    calls: [],
    txnState: 'pending',
    updateState: 'idle',
    disconnectRefuse: false,
    disconnectState: undefined,
    disconnectNoUplink: false,
    confirmLost: false,
    joinState: undefined,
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
      const joined = path === '/api/v1/wifi/join' ? state.joinState : undefined;
      state.txnState = joined ?? 'pending';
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

export function writeCount(state: SeamState, path: string): number {
  return state.calls.filter((c) => c.path === path && c.method === 'POST').length;
}

export function summaryReads(state: SeamState): number {
  return state.calls.filter((c) => c.path === '/api/v1/wifi' && c.method === 'GET').length;
}

export async function activateByText(page: Page, text: string, key: 'Enter' | ' ' = 'Enter') {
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

export async function reopenJoinNeighbor2(page: Page) {
  await page.keyboard.press('Enter');
  const joinBtn = page.locator('[role="dialog"] [aria-label="Join Neighbor2"]');
  await expect(joinBtn).toBeVisible();
  await joinBtn.click();
  await expect(page.locator('[role="dialog"] input')).toBeVisible();
}

export async function openRestartConfirm(page: Page) {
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
