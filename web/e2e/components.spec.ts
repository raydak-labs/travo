import { expect, test } from '@playwright/test';
import { expectNoHorizontalOverflow, openRoute } from './helpers';
import {
  activateByText,
  installSeams,
  openRestartConfirm,
  reopenJoinNeighbor2,
  summaryReads,
  writeCount,
} from './seams';

// Dark-mode contrast is verified across every route in a11y.spec.ts; behavioral
// interaction checks only vary by viewport width (mobile drawer vs desktop layout).
const scheme = 'dark' as const;

for (const width of [390, 1280] as const) {
  test.describe(`components (${width}px)`, () => {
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
      await expect(page.getByRole('button', { name: 'Show characters' })).toBeFocused();
      await page.keyboard.press('Tab');
      expect(
        await page.evaluate(() => document.activeElement?.textContent?.trim()),
        'join Tab order',
      ).toBe('Cancel');
      await page.keyboard.press('Tab');
      await page.keyboard.press('Tab');
      await page.keyboard.press('Tab');
      await page.keyboard.press('Tab');
      await expect(input, 'join focus trap').toBeFocused();
      expect(
        await page.evaluate(() => {
          const field = document.activeElement?.closest('[data-slot="input-group"]');
          return field ? getComputedStyle(field).outlineStyle : 'none';
        }),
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

    test('a join the daemon kept shows its result without a prompt', async ({ page }) => {
      const state = await installSeams(page);
      state.joinState = 'confirmed';
      await openRoute(page, '/internet?connect', { width, height: 844, scheme });
      await page.locator('[role="dialog"] [aria-label="Join Neighbor2"]').click();
      await page.locator('[role="dialog"] input').fill('test-password');
      await page.keyboard.press('Enter');
      await expect(page.locator('[data-sonner-toast]')).toContainText('Connected to Neighbor2');
      await expect(page.locator('body')).not.toContainText('Keep this change?');
      expect(state.calls.filter((c) => c.path.startsWith('/api/v1/transactions/'))).toEqual([]);
      await expectNoHorizontalOverflow(page);
    });

    test('Save appears with the first edit and leaves when it is undone', async ({ page }) => {
      await installSeams(page);
      await openRoute(page, '/system', { width, height: 844, scheme });
      const save = page.getByRole('button', { name: 'Save settings' });
      const hostname = page.getByLabel('Hostname');
      await expect(hostname).not.toHaveValue('');
      await expect(save).toHaveCount(0);
      const before = await hostname.inputValue();
      await hostname.fill(`${before}2`);
      await expect(save).toBeEnabled();
      await hostname.fill(before);
      await expect(save).toHaveCount(0);
    });

    test('moving an uplink reorders the list, keeps the focus and offers to apply', async ({
      page,
    }) => {
      await installSeams(page);
      await openRoute(page, '/internet', { width, height: 844, scheme });
      const card = page.getByRole('region', { name: 'Uplinks', exact: true });
      const rows = card.getByRole('list', { name: 'Uplinks' }).getByRole('listitem');
      const down = card.getByRole('button', { name: 'Move Ethernet down' });
      await expect(rows.first()).toContainText('1. Ethernet');
      await expect(card.getByRole('button', { name: 'Apply order' })).toHaveCount(0);
      await expect(card.getByRole('button', { name: 'Move Ethernet up' })).toBeDisabled();
      await down.focus();
      await page.keyboard.press('Enter');
      await expect(rows.first()).toContainText('1. WiFi');
      await expect(down, 'the focus moves with the row').toBeFocused();
      await page.keyboard.press('Enter');
      await expect(card.getByRole('button', { name: 'Move Ethernet up' })).toBeFocused();
      await expect(card.getByRole('button', { name: 'Apply order' })).toBeVisible();
      await card.getByRole('button', { name: 'Cancel' }).click();
      await expect(rows.first()).toContainText('1. Ethernet');
      await expectNoHorizontalOverflow(page);
    });

    test('system restart, firmware update apply, VPN profile validation and tunnel toggle', async ({
      page,
    }) => {
      const state = await installSeams(page);

      await openRoute(page, '/system', { width, height: 844, scheme });
      await openRestartConfirm(page);
      expect(writeCount(state, '/api/v1/system/reboot'), 'reboot confirmation does not write').toBe(
        0,
      );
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
      expect(writeCount(state, '/api/v1/system/update/apply'), 'update Cancel does not write').toBe(
        0,
      );

      await activateByText(page, 'Apply update');
      await expect(page.getByRole('alertdialog')).toBeVisible();
      await activateByText(page, 'Apply update');
      await expect(page.getByRole('alertdialog')).toHaveCount(0);
      await expect(page.locator('body')).toContainText('Version 0.1.1 installed.');
      expect(writeCount(state, '/api/v1/system/update/apply'), 'update submits exactly once').toBe(
        1,
      );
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
