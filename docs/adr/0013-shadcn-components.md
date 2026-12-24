# 0013 Copied shadcn-svelte components

Status: accepted; gzip budgets removed by [0036](0036-no-ui-size-limits.md)

Use the shadcn-svelte CLI to install the components the SPA renders. The pinned
devDependency is 1.8.2. Reapply with
`pnpm -C web exec shadcn-svelte add --overwrite --yes` and the component names.
That writes the registry source into `web/src/lib/components/ui`. The installed
set is button, input, label, textarea, card, badge, alert, skeleton, table,
collapsible, dialog, sheet, alert-dialog, and sonner (#170), dropdown-menu and select
(#330), switch, hover-card and checkbox (UI structure v2), popover (InfoTip), then empty, field, item, spinner, toggle-group (with toggle for its variants) and tooltip (library-first pass, #318), input-group, progress, radio-group and separator (#455). The registry switch and checkbox style their states with
`data-checked:` / `data-unchecked:`, which bits-ui 2.21 does not set; the copies use
`data-[state=checked]:` / `data-[state=unchecked]:` instead, and popover-content uses `data-[state=open]:` / `data-[state=closed]:` for the same reason, so reapply that after a reinstall. Adding a component
re-offers `button`; keep the app's button (disabled anchor rule below) instead of
overwriting it. The sonner wrapper takes the app's `data-theme` value as `theme`
instead of `mode-watcher`, which is not installed. Pages use these through the
confirm / toast pattern in [web-ui.md](../web-ui.md).
The dialog, alert-dialog, sheet, dropdown-menu (content, sub-content, sub-trigger) and select content copies likewise use `data-[state=open]:` / `data-[state=closed]:` instead of `data-open:` / `data-closed:`, and `tw-animate-css` (imported in `web/src/app.css`) provides their animation utilities. `dialog-content` also has a maximum height and scrolls, so a long form stays reachable on a low window. The separator copy uses `data-[orientation=horizontal]:` / `data-[orientation=vertical]:` instead of `data-horizontal:` / `data-vertical:`: bits-ui sets only `data-orientation`.

Those files use `tailwind-variants` and `cn`. `web/src/lib/utils.ts` re-exports
`cn`. An earlier probe at 95ecdf0 fit a 40 KB shell only by replacing that
default with a static class lookup (63,878 B shell and 19,152 B WiFi chunk for
stock Button and Dialog; 39,757 B shell after the fork). The fork is gone. Gzip
budgets are shell 128 KB, each other JS chunk 24 KB, and total 320 KB
([0004](0004-frontend-stack.md)). The CLI reinstall measures 69,108 B shell,
10,265 B largest lazy chunk, and 113,836 B total.

The product palette stays on `data-theme`. Default utilities read it through
the existing `--color-*` mappings, plus `--color-muted` and `--radius-md`.
App wrappers still own page contracts: Section keeps an h2, PageHeader owns the page's h1, status colors stay on
Badge, and the mobile sheet is constrained to the sidebar width. Close labels
use Paraglide. A disabled anchor Button does not run its click handler.
The component source is not an npm package, so `package.json` does not carry
its MIT notice. That notice ships once, as
`web/static/shadcn-svelte-LICENSE.txt`, which the build copies into `dist`.
The notices of packages bundled from `node_modules` are generated on every build
into `dist/THIRD-PARTY-LICENSES.md` (`build.license` in `web/vite.config.ts`).
Vite does not see generated code, CSS packages or its own preload helper, so
`UNLISTED_PACKAGES` in the same file names those packages by hand (Paraglide, Tailwind CSS,
tw-animate-css, Vite). `web/scripts/license-notices.mjs` appends their licence files from
`node_modules` and fails the build when a package or its licence file is missing. A new code
generator or CSS package must be added to that list. Orval (MIT) is not on it: its output is
our API's types and calls plus one small header-merging helper (`getHeaders`), and its npm
package has no licence file.

Dialogs load on demand with their routes; the toaster is part of the shell
(79.7 KB shell gzip after #170). Accessibility remains implemented by
Bits UI. No router or device behavior changes are part of adoption. The
inventory lives in [the migration evidence](https://github.com/raydak-labs/travo/blob/v0.2.0/docs/testing/shadcn-migration.md).

## Library-first pass (#318)

Wrappers kept, with the registry parts they are built from, so call sites did not change:

- `EmptyState`: `empty` (Root, Header, Media icon, Title, Description, Content).
- `SettingsRow`: `field` (horizontal Field, Content, Label or Title, Description). It keeps `data-slot="settings-row"` on the Field because dividers and tests select on it. Without a control id the label is a `FieldTitle`, not a `<label>`.
- `LinkRow`: `item` (Item, Content, Title, Description, Actions) with the stretched link inside the title.
- `PasswordField`: `field` (Label, `Field.Error` with `id` for `aria-describedby`; the error is a `role="alert"` div).
- `SecretInput`: `input-group` (Input, Addon, Button) with an eye button. shadcn has no secret input of its own; `input-group` is its pattern for one. `PasswordField` uses it.
- `ServiceRow`: `item`, like `LinkRow`. `LoadState`: `skeleton`, and `Notice` (`alert`) for a failed read.
- Form parts: `checkbox`, `radio-group`, `FieldSet` with `FieldLegend`, and `FieldError` for the error of a form. Dialogs use `Dialog.Header` and `Dialog.Footer` and keep the look of `Dialog.Content`.
- `HeaderToggle` and `MapBadge`: `tooltip` replaces `title=`. The tooltip opens on hover and focus; its trigger is the switch (`HeaderToggle`, only when a hint is given) or the badge link (`MapBadge`; a badge without `href` gets `tabindex="0"`). `Tooltip.Provider` is mounted inside each wrapper because bits-ui throws without one. Tooltips do not open on touch tap; text a touch user must read stays in `InfoTip`.
- Range buttons in `StatsHistoryCard` and `DataUsage`: `toggle-group` `type="single"` (roving arrow keys, `role="radio"`, `aria-checked`, `data-state=on|off`); a click on the active item is ignored so one range is always selected.
- `SystemLogs` entries and the `SystemOpenWrtCard` package list: `collapsible` instead of `<details>`. `accordion` was not kept: its trigger wraps every row in a heading, which would add hundreds of headings to the logs page and break the heading-level rule.
- `TransactionToast`: `spinner` (decorative, `aria-hidden`). The WiFi scan button keeps its spinning `RefreshCw` icon, which is not a loading spinner.

Registry classes adapted to bits-ui 2.22 attributes: `tooltip-content` (`data-[state=instant-open|delayed-open|closed]`), `toggle-group` and its item (`data-[orientation=...]`), `field-label` (`has-data-[state=checked]`), `field-description` (`group-has-data-[orientation=horizontal]`). The `field` and `item` index files import under non-shadowing names (`FieldError`, `FieldSet`) because biome rejects `Error` and `Set`.

Own components, because the registry has no counterpart: the network map, `TimeSeriesChart` (uPlot), `SignalIcon`, `StatusDot`, `Stat` with `StatStrip`, and the page layout (`PageHeader`, `Section` around `card`, `Columns`, `GroupHeading`). Plain HTML controls stay in two cases: hidden file inputs behind a `Button` (the native picker shows the browser's language) and the backdrop shown when the mobile navigation chunk fails to load.

Not adopted: the registry `sidebar` (the shell, now `web/src/routes/+layout.svelte`, and MobileNav stay). It cannot keep the mobile navigation contract of [0004](0004-frontend-stack.md):

- `sidebar-provider.svelte` writes `document.cookie` on every open change (flagged by biome) and registers a window Ctrl+B shortcut; collapse state would live in a cookie, not in `persistedNavState()` (the shell).
- `sidebar.svelte` mounts its own `Sheet` in the shell chunk when `isMobile`, so the lazily loaded `MobileNav` chunk, its load-error fallback and the Escape handling before the chunk loads (the shell's `onDrawerKey`) would go. It also exposes no `onOpenAutoFocus` / `onCloseAutoFocus`, so focus cannot be moved to Close and back to Menu, and it hides the sheet's close button (`[&>button]:hidden`).
- Its menu parts (`sidebar-menu-sub*`) model nested groups without the split link and chevron button the nav uses (overview link plus an independent expand toggle).
