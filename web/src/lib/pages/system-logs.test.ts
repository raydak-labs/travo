import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { getGetSystemLogQueryKey } from '../api/gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import SystemLogs from './SystemLogs.svelte';

describe('System log page', () => {
  beforeEach(resetQueries);
  it('shows entries with level, program and the truncation note', () => {
    // Shapes from testdata/device/axt1800-25.12.6/logs/logread.txt.
    seedQuery(getGetSystemLogQueryKey({ lines: 500 }), {
      entries: [
        {
          time: '2026-11-17T21:58:37',
          facility: 'daemon',
          level: 'err',
          program: 'procd',
          message: 'Got unexpected signal 1',
        },
        {
          time: '2026-11-17T21:58:34',
          facility: 'user',
          level: 'notice',
          program: '',
          message: 'Added device handler type: vrf',
        },
      ],
      truncated: true,
    });
    const body = render(SystemLogs).body;
    expect(body).toContain('11-17 21:58:37');
    expect(body).toContain('procd');
    expect(body).toContain('Got unexpected signal 1');
    expect(body).toMatch(/text-danger[^>]*>err</);
    expect(body).not.toContain('data-slot="badge"');
    expect(body).toContain('Showing the newest 2 matching lines.');
    expect(body).toMatch(/<h1[^>]*>Logs<\/h1>/);
    expect(
      body.match(/data-slot="collapsible-trigger"[\s\S]*?aria-expanded="false"/g),
    ).toHaveLength(2);
  });

  it('says when nothing matches', () => {
    seedQuery(getGetSystemLogQueryKey({ lines: 500 }), { entries: [], truncated: false });
    expect(render(SystemLogs).body).toContain('No log lines match.');
  });
});
