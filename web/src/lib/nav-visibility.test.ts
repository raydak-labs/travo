import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.hoisted(() => {
  Object.assign(globalThis, { window: globalThis });
});

import { QueryObserver } from '@tanstack/svelte-query';
import { getAdGuardQueryKey, getSqmQueryKey } from './api/gen/@tanstack/svelte-query.gen';
import { APIRequestError } from './api/request';
import { isServicesUnavailable, isSqmAbsent, visibleNavChildren } from './nav-state';
import { apiQueryOptions, invalidate, queryClient } from './query';
import { resetQueries } from './query.test-helper';

describe('shell nav visibility via TanStack Query', () => {
  beforeEach(resetQueries);

  it('shows SQM after invalidating getSqmQueryKey without a reload', async () => {
    const fetchSqm = vi
      .fn()
      .mockRejectedValueOnce(new APIRequestError('SQM not installed', 503, 'sqm_not_installed'))
      .mockResolvedValueOnce({ enabled: false });

    const observer = new QueryObserver(
      queryClient,
      apiQueryOptions(getSqmQueryKey(), fetchSqm, undefined, true),
    );
    const destroy = observer.subscribe(() => {});
    try {
      await vi.waitFor(() => expect(observer.getCurrentResult().isError).toBe(true));
      const absent = isSqmAbsent(observer.getCurrentResult().error);
      expect(absent).toBe(true);
      expect(visibleNavChildren('services', absent)).not.toContain('/services/sqm');

      await invalidate(getSqmQueryKey());
      await vi.waitFor(() => expect(observer.getCurrentResult().isSuccess).toBe(true));
      const afterInstall =
        observer.getCurrentResult().isError && isSqmAbsent(observer.getCurrentResult().error);
      expect(afterInstall).toBe(false);
      expect(visibleNavChildren('services', afterInstall)).toContain('/services/sqm');
    } finally {
      destroy();
    }
  });

  it('keeps SQM visible on non-absent failures and hides Services only on 503', async () => {
    const fetchSqm = vi.fn().mockRejectedValueOnce(new APIRequestError('timeout', 500));
    const fetchAdGuard = vi.fn().mockRejectedValueOnce(new APIRequestError('unavailable', 503));

    const sqmObserver = new QueryObserver(
      queryClient,
      apiQueryOptions(getSqmQueryKey(), fetchSqm, undefined, true),
    );
    const adguardObserver = new QueryObserver(
      queryClient,
      apiQueryOptions(getAdGuardQueryKey(), fetchAdGuard, undefined, true),
    );
    const destroySqm = sqmObserver.subscribe(() => {});
    const destroyAdGuard = adguardObserver.subscribe(() => {});
    try {
      await vi.waitFor(() => expect(sqmObserver.getCurrentResult().isError).toBe(true));
      await vi.waitFor(() => expect(adguardObserver.getCurrentResult().isError).toBe(true));
      expect(isSqmAbsent(sqmObserver.getCurrentResult().error)).toBe(false);
      expect(visibleNavChildren('services', false)).toContain('/services/sqm');
      expect(isServicesUnavailable(adguardObserver.getCurrentResult().error)).toBe(true);
      expect(isServicesUnavailable(new APIRequestError('err', 500))).toBe(false);
    } finally {
      destroySqm();
      destroyAdGuard();
    }
  });
});
