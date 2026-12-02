import Inbox from '@lucide/svelte/icons/inbox';
import { createRawSnippet } from 'svelte';
import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import CardGrid from './CardGrid.svelte';
import EmptyState from './EmptyState.svelte';
import GroupHeading from './GroupHeading.svelte';
import HeaderToggle from './HeaderToggle.svelte';
import PageHeader from './PageHeader.svelte';
import Section from './Section.svelte';
import SelectField from './SelectField.svelte';
import SettingsRow from './SettingsRow.svelte';
import { switchState } from './switch-html.test-helper';

const snippet = (html: string) => createRawSnippet(() => ({ render: () => html }));
const tags = (body: string, tag: string) =>
  body.match(new RegExp(`<${tag}[\\s>]`, 'g'))?.length ?? 0;

describe('PageHeader', () => {
  it('renders the one h1 with its description and actions', () => {
    const { body } = render(PageHeader, {
      props: {
        title: 'WiFi',
        description: 'About WiFi',
        actions: snippet('<button>Refresh</button>'),
      },
    });
    expect(tags(body, 'h1')).toBe(1);
    expect(body).toMatch(/<h1[^>]*>WiFi<\/h1>/);
    expect(body).toContain('About WiFi');
    expect(body).toContain('<button>Refresh</button>');
    expect(tags(body, 'h2')).toBe(0);
  });

  it('centres the actions vertically in their row', () => {
    const { body } = render(PageHeader, {
      props: { title: 'WiFi', actions: snippet('<button>Refresh</button>') },
    });
    expect(body).toMatch(/<div class="[^"]*\bitems-center\b[^"]*"><button>Refresh/);
  });

  it('leaves out description and actions when not given', () => {
    const { body } = render(PageHeader, { props: { title: 'WiFi' } });
    expect(body).not.toContain('<p');
    expect(body).not.toContain('<button');
  });
});

describe('Section', () => {
  it('renders one card surface with an h2 that labels the region', () => {
    const { body } = render(Section, {
      props: {
        title: 'Saved uplinks',
        description: 'Rejoined first',
        children: snippet('<p>ROWS</p>'),
      },
    });
    expect(tags(body, 'h1')).toBe(0);
    expect(tags(body, 'h2')).toBe(1);
    const id = body.match(/<h2 id="([^"]+)"/)?.[1];
    expect(id).toBeTruthy();
    expect(body).toContain(`aria-labelledby="${id}"`);
    expect(body).toContain('role="region"');
    expect(body).toContain('data-slot="card"');
    expect(body).toContain('Rejoined first');
    expect(body).toContain('<p>ROWS</p>');
  });

  it('fills the row height and pins the footer to the bottom', () => {
    const { body } = render(Section, {
      props: {
        title: 'WAN',
        children: snippet('<p>ROWS</p>'),
        footer: snippet('<button>Save</button>'),
      },
    });
    expect(body).toMatch(/<div[^>]*data-slot="card"[^>]*class="[^"]*\bh-full\b/);
    expect(body).toMatch(/<div[^>]*data-slot="card-content"[^>]*class="[^"]*\bflex-1\b/);
    expect(body).toMatch(/<div[^>]*data-slot="card-footer"[^>]*class="[^"]*\bmt-auto\b/);
  });

  it('puts actions in the card action slot', () => {
    const { body } = render(Section, {
      props: {
        title: 'Nearby',
        actions: snippet('<button>Scan</button>'),
        children: snippet('<p></p>'),
      },
    });
    expect(body).toMatch(/data-slot="card-action"[^>]*><button>Scan<\/button>/);
  });
});

describe('CardGrid', () => {
  it('stretches the cards of a row to equal height', () => {
    const { body } = render(CardGrid, { props: { children: snippet('<section></section>') } });
    expect(body).toContain('items-stretch');
    expect(body).not.toContain('items-start');
  });
});

describe('HeaderToggle', () => {
  const toggle = (
    props: Partial<{
      checked: boolean;
      disabled: boolean;
      stale: boolean;
      title: string | undefined;
    }> = {},
  ) =>
    render(HeaderToggle, {
      props: {
        id: 'tunnel',
        label: 'Tunnel',
        status: 'Connected',
        kind: 'ok',
        checked: true,
        title: 'Last handshake 1m ago',
        onchange: () => {},
        ...props,
      },
    }).body.replace(/<!--[^>]*-->/g, '');

  it('combines the label, the state chip and the switch in one control', () => {
    const body = toggle();
    expect(body).not.toContain('title=');
    expect(body).toMatch(/<label[^>]*for="tunnel"[^>]*>Tunnel<\/label>/);
    expect(body).toMatch(/status-ok[^>]*>Connected</);
    expect(body).not.toContain('status-stale');
    expect(switchState(body, 'tunnel')).toEqual({ checked: true, disabled: false });
  });

  it('keeps the hint on the focusable switch as a tooltip, not a title attribute', () => {
    const body = toggle();
    expect(body).toMatch(/<button[^>]*data-tooltip-trigger=""[^>]*id="tunnel"[^>]*role="switch"/);
    expect(switchState(body, 'tunnel')).toEqual({ checked: true, disabled: false });
    expect(toggle({ title: undefined })).not.toContain('data-tooltip-trigger');
  });

  it('keeps the hint of a disabled switch on a named, focusable wrapper', () => {
    const body = toggle({ disabled: true });
    expect(body).toMatch(
      /<span [^>]*data-tooltip-trigger=""[^>]*tabindex="0"[^>]*role="group"[^>]*aria-label="Tunnel"/,
    );
    expect(body).not.toMatch(/<span [^>]*type="button"/);
    expect(switchState(body, 'tunnel')).toEqual({ checked: true, disabled: true });
  });

  it('marks a stale state and shows an off, disabled switch', () => {
    const body = toggle({ checked: false, disabled: true, stale: true });
    expect(body).toMatch(/status-stale[^>]*>Last known value</);
    expect(switchState(body, 'tunnel')).toEqual({ checked: false, disabled: true });
  });
});

describe('SettingsRow', () => {
  it('associates the label with its control by id', () => {
    const { body } = render(SettingsRow, {
      props: { label: 'Custom MAC', for: 'mac', control: snippet('<input id="mac">') },
    });
    expect(body.replace(/<!--[^>]*-->/g, '')).toMatch(
      /<label data-slot="field-label"[\s\S]*?for="mac"[\s\S]*?>Custom MAC<\/label>/,
    );
    expect(body).toContain('<input id="mac">');
  });

  it('shows the label as text without a control id, and the description', () => {
    const { body } = render(SettingsRow, {
      props: {
        label: 'Address',
        description: 'Policy: default',
        control: snippet('<button>Random</button>'),
      },
    });
    expect(body).not.toContain('<label');
    expect(body).toContain('Address');
    expect(body).toContain('Policy: default');
    expect(body).toContain('data-slot="settings-row"');
  });
});

describe('EmptyState', () => {
  it('renders the icon hidden, the title, text and action', () => {
    const { body } = render(EmptyState, {
      props: {
        icon: Inbox,
        title: 'No saved uplinks',
        text: 'Save one',
        action: snippet('<button>Scan</button>'),
      },
    });
    expect(body).toContain('aria-hidden="true"');
    expect(body).toContain('No saved uplinks');
    expect(body).toContain('Save one');
    expect(body).toContain('<button>Scan</button>');
    expect(body).not.toContain('role="alert"');
  });
});

describe('GroupHeading', () => {
  it('is an h3 by default', () => {
    const { body } = render(GroupHeading, { props: { label: 'Guest network' } });
    expect(body).toMatch(/<h3[^>]*>Guest network<\/h3>/);
  });

  it('is an h2 at page level', () => {
    const { body } = render(GroupHeading, {
      props: { label: 'Connections', level: 2, id: 'connections' },
    });
    expect(body).toMatch(/<h2 id="connections"[^>]*>Connections<\/h2>/);
    expect(tags(body, 'h3')).toBe(0);
  });
});

describe('SelectField', () => {
  const options = [
    { value: '', label: 'All levels' },
    { value: 'warn', label: 'warn and worse' },
  ];

  it('shows the label of an empty-string value, not a blank trigger', () => {
    const { body } = render(SelectField, { props: { value: '', options } });
    expect(body).toMatch(/data-slot="select-trigger"[\s\S]*?All levels/);
  });

  it('shows the label of the selected value', () => {
    const { body } = render(SelectField, { props: { value: 'warn', options } });
    expect(body).toContain('warn and worse');
    expect(body).not.toContain('All levels');
  });

  it('forwards id and aria-label to the combobox trigger for accessible naming', () => {
    const { body } = render(SelectField, {
      props: { id: 'level-select', 'aria-label': 'Log level', value: '', options },
    });
    expect(body).toContain('id="level-select"');
    expect(body).toContain('aria-label="Log level"');
  });
});
