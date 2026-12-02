import { PersistedState } from 'runed';
import { storageWindow } from './nav-state';

type Theme = 'light' | 'dark';

// The key and raw values are shared with the inline script in src/app.html that sets the first paint.
const stored = new PersistedState<Theme>(
  'theme',
  document.documentElement.getAttribute('data-theme') === 'light' ? 'light' : 'dark',
  {
    serializer: { serialize: (t) => t, deserialize: (raw) => (raw === 'light' ? 'light' : 'dark') },
    window: storageWindow(),
    syncTabs: false,
  },
);

// PersistedState reads back from storage; when the write fails the toggle must still apply.
let current = $state<Theme>(stored.current);

export const theme = {
  get value(): Theme {
    return current;
  },
  toggle(): void {
    current = current === 'dark' ? 'light' : 'dark';
    stored.current = current;
    document.documentElement.setAttribute('data-theme', current);
  },
};
