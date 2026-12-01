import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { getSshKeysQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import SystemSSHKeysCard from './SystemSSHKeysCard.svelte';

describe('SSH keys card', () => {
  beforeEach(resetQueries);
  it('lists keys by comment and fingerprint with a labelled remove', () => {
    seedQuery(getSshKeysQueryKey(), {
      keys: [
        {
          id: 'a'.repeat(64),
          type: 'ssh-ed25519',
          comment: 'laptop',
          fingerprint: 'SHA256:wDQ6rSZgjr4cNqg9V83faMCsq8u5Q3JFikiOxv5Rw84',
        },
      ],
      unmanaged: 2,
    });
    const body = render(SystemSSHKeysCard).body;
    expect(body).toContain('laptop');
    expect(body).toContain('SHA256:wDQ6rSZgjr4cNqg9V83faMCsq8u5Q3JFikiOxv5Rw84');
    expect(body).toContain('aria-label="Remove laptop"');
    expect(body).toContain('2 more line(s)');
    expect(body).toContain('Add key');
  });

  it('empty: says so and hides the unmanaged note', () => {
    seedQuery(getSshKeysQueryKey(), { keys: [], unmanaged: 0 });
    const body = render(SystemSSHKeysCard).body;
    expect(body).toContain('No SSH keys yet.');
    expect(body).not.toContain('more line(s)');
  });
});
