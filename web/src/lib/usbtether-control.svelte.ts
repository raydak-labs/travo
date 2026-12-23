import { onDestroy } from 'svelte';
import { getGetUsbTetherQueryKey, setUsbTether } from './api/gen';
import { attachGuardedTxn, createGuardedTxn } from './guarded-txn.svelte';
import { m } from './paraglide/messages.js';
import { apiQuery, invalidate } from './query';
import type { createConfirm } from './ui/confirm.svelte';
import { notify } from './ui/notify';
import {
  fetchUsbTether,
  installDrivers,
  type Phone,
  usbTetherRefusal,
  withIphoneHint,
} from './usbtether';

/**
 * The USB uplink: its status, binding or releasing a phone, and the drivers. Call it in the component
 * that stays on the page: the dialog closes while the transaction still waits for Keep or Roll back.
 */
export function createUsbTetherControl(confirm: ReturnType<typeof createConfirm>) {
  const query = apiQuery(() => getGetUsbTetherQueryKey(), fetchUsbTether, 5000);
  // The link the next enable binds; empty lets the daemon pick the only detected one.
  let chosen = '';
  const txn = createGuardedTxn<boolean>(() => invalidate(getGetUsbTetherQueryKey()), {
    submit: (enabled, signal) =>
      setUsbTether(enabled && chosen ? { enabled, device: chosen } : { enabled }, { signal }),
    refusal: (code) => {
      const r = usbTetherRefusal(code);
      return r.error ? { error: withIphoneHint(r.error, query.data, chosen) } : r;
    },
    confirmed: m.usbtether_confirmed,
    rolledBack: () => withIphoneHint(m.usbtether_rolled_back(), query.data, chosen),
    rollbackFailed: m.usbtether_rollback_failed,
  });
  attachGuardedTxn('usbtether', txn, m.usbtether_applying);
  const request = new AbortController();
  let installing = $state<Phone>();
  onDestroy(() => {
    request.abort();
  });

  return {
    query,
    get data() {
      return query.data;
    },
    get busy() {
      return txn.busy;
    },
    get installing() {
      return installing;
    },
    async install(phone: Phone) {
      if (installing) return;
      installing = phone;
      notify.progress(m.usbtether_installing(), 'usbtether-install');
      const result = await installDrivers(phone, request.signal);
      if (request.signal.aborted) return;
      installing = undefined;
      if ('error' in result) notify.error(result.error, 'usbtether-install');
      else notify.success(result.message, 'usbtether-install');
      await invalidate(getGetUsbTetherQueryKey());
    },
    /**
     * Both directions change which uplink carries traffic; disabling the only uplink cuts the router
     * off. An iPhone only carries traffic once it is unlocked, trusts the router and shares its
     * hotspot. Resolves to whether the user agreed.
     */
    async change(enable: boolean, device = '', kind = ''): Promise<boolean> {
      const help =
        kind === 'ipheth'
          ? `${m.usbtether_enable_help()} ${m.usbtether_iphone_hint()}`
          : m.usbtether_enable_help();
      const ok = await confirm.ask({
        title: enable ? m.usbtether_enable_title({ device }) : m.usbtether_disable_title(),
        description: enable ? help : m.usbtether_disable_help(),
        action: enable ? m.usbtether_enable() : m.usbtether_disable(),
        tone: enable ? 'default' : 'danger',
      });
      if (!ok) return false;
      chosen = device;
      void txn.run(enable);
      return true;
    },
  };
}

export type UsbTetherControl = ReturnType<typeof createUsbTetherControl>;
