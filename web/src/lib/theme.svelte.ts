import { PersistedState } from 'runed';
import { storageWindow } from './nav-state';

type Theme = 'light' | 'dark';

// The key and raw values are shared with the inline script in index.html that sets the first paint.
const stored = new PersistedState<Theme>(
  'theme',
  document.documentElement.getAttribute('data-theme') === 'light' ? 'light' : 'dark',
  {
    serializer: { serialize: (t) => t, deserialize: (raw) => (raw === 'light' ? 'light' : 'dark') },
    window: storageWindow(),
    syncTabs: false,
  },
);

export const theme = {
  get value(): Theme {
    return stored.current;
  },
  toggle(): void {
    stored.current = stored.current === 'dark' ? 'light' : 'dark';
    document.documentElement.setAttribute('data-theme', stored.current);
  },
};
