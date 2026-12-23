import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import type { MACPolicy } from '../api/gen';
import WiFiMACDialog from './WiFiMACDialog.svelte';

function page(data: MACPolicy | null, isError = false): string {
  const policy = {
    data,
    error: isError ? new Error('boom') : null,
    isPending: false,
    isError,
    isFetching: false,
    refetch: () => {},
  };
  return render(WiFiMACDialog, { props: { open: true, policy, apply: async () => true } }).body;
}

describe('WiFi uplink MAC dialog', () => {
  it('asks for an uplink when there is none', () => {
    expect(page(null)).toContain('Join an uplink first.');
  });

  it('keeps "no uplink" as the last known value when a refresh fails', () => {
    const body = page(null, true);
    expect(body).toContain('Join an uplink first.');
    expect(body).toContain('Last known value');
  });

  it('marks the mode in force, asks for an address only for Custom, and saves nothing unchanged', () => {
    const policy: MACPolicy = {
      mode: 'random',
      effective: '02:11:22:33:44:55',
    };
    const body = page(policy);
    const picked = body.split('data-state="on"')[1]?.split('</button>')[0];
    expect(picked).toContain('Random');
    expect(body).not.toContain('wifi-mac-custom');
    expect(body).toMatch(/<button[^>]*type="submit"[^>]*\sdisabled/);
    expect(page({ ...policy, mode: 'custom' })).toContain('wifi-mac-custom');
  });
});
