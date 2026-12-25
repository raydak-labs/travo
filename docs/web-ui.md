# Web UI patterns

Every page uses the same three tools from `web/src/lib/ui/`. A new page follows them
instead of putting warnings, confirm buttons or result text at the bottom of a form.

## Ask before a risky change: `ConfirmDialog`

For a change that can cut the user off, drop clients or lose data (reboot, update,
lockout override, disabling an AP or the tunnel, kill switch, forgetting a saved
uplink, deleting a profile, the captive DNS bypass):

```svelte
<script lang="ts">
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';

const confirm = createConfirm();
async function restart() {
  const ok = await confirm.ask({
    title: m.reboot_confirm_title(),
    description: m.reboot_confirm(),
    action: m.reboot_router(), // the button names the action, never "OK"
    tone: 'danger',
  });
  if (ok) void send();
}
</script>

<ConfirmDialog {confirm} />
```

`ask` resolves `false` on Cancel, Escape or a newer question. The dialog is the
shadcn-svelte AlertDialog; Cancel is focused first. A daemon refusal that the user may
override (`wifi_lockout_risk`) opens the same dialog and resends with the acknowledge flag
only on the action.

## Guarded transactions: `transactionToast`

A change that runs through the transaction module (WiFi join and AP edits, VPN tunnel,
kill switch, split tunnel) maps its state to a `TxnPhase` and mirrors it into one toast:

```ts
transactionToast('vpn-killswitch', () => controlPhase(control, m.vpn_kill_applying()),
  (ok) => void control.settle(ok));
```

The toast shows progress, then the confirm window with a countdown and Keep change /
Roll back, then the outcome (confirmed, rolled back, rollback failed, refused). Open
phases cannot be swiped away and close with their page; errors stay until dismissed.
Write a pure `…Phase` mapper for a new flow (see `joinPhase`, `controlPhase`) and test it.

A WiFi join may answer `confirmed` at once: the daemon kept it because the join was proven and
the caller is wired ([ADR 0050](adr/0050-wired-join-self-confirm.md)). The toast then goes from progress straight to the outcome and
says that the change was kept and why. The page never decides this itself; `pending` always
shows the confirm window. When the kept change was a join from the scan list, `saved_uplink` on
that answer says whether the network was saved, and the toast adds it.

In the Connect to WiFi list, the network of the enabled uplink with a link carries a Connected chip
and stays joinable for a new password; its button reads Rejoin. A row shows the security of the strongest access point with
that name, and the chip needs a security the uplink is configured for: an open network that only
shares the uplink's name has none. Every scan rereads the WiFi status for it; when that read
fails, no network is marked.

## Other results: `notify`

Saved, deleted, imported, failed: `notify.success(text)`, `notify.error(text)`. A long
action shows `notify.progress(text, id)` and finishes with `notify.success/error(text, id)`.
Field validation stays next to its field; long-lived state (a failed load, AdGuard
fail-open, an update in progress) stays in the card.

The shell mounts the one `Toaster` (svelte-sonner) in `web/src/routes/+layout.svelte`. `mise run screenshots`
also captures a dialog, the pending toast and a result toast.

## Layout

Pages are built from the wrappers in `web/src/lib/ui/`; a page never hand-rolls a card,
a heading or row spacing. Controls are the copied shadcn-svelte components
([ADR 0013](adr/0013-shadcn-components.md)); a hand-made control needs a measured reason there.
A new component is only for behaviour none of them provides. An established library beats a hand-rolled
reimplementation when the ADRs allow it
([ADR 0004](adr/0004-frontend-stack.md), [ADR 0013](adr/0013-shadcn-components.md), [ADR 0036](adr/0036-no-ui-size-limits.md)).

| Component | Use it for |
|---|---|
| `PageHeader` | The top of every page: `title` (the page's one `h1`), optional `description` and `actions` (vertically centred in one row, right of the title from `sm`, below it on phones). |
| `Section` | Each block of the page: an `h2` `title` on the page, optional `info` (an `InfoTip` beside it), `actions` (on the title's line) and `description` (below), then one surface with the rows. `footer` (bottom right: the Save of an edit form) shows while `footerOpen`. Every section has a surface, also for a single switch: the switch sits in a row; `bare` leaves the surface to the content. There is no other card wrapper. |
| `SettingsRow` | (built from `Field`) One setting, fact or form field inside a `Section`: `label` (with an optional `info` tip) and `description` left, the `control` snippet right; one too wide for the row wraps below, and on phones a text field (`w-64`) then fills the card. Pass `for` when the control has an id. Consecutive rows get a divider by themselves. |
| `LinkRow` | (built from `Item`) A `SettingsRow` that opens another page: the whole row is the link and ends in a chevron; an optional switch or value sits before the chevron and does not follow the link. `load` is the read behind the row: its error takes the full width below. |
| `HeaderToggle` | (hint as a `Tooltip` on the switch) The on/off switch of a page's subject in the `PageHeader` actions: label, state chip (and stale chip) and `Switch` in one bordered control, as high as a small button. `hideLabel` keeps a label that repeats the page title for screen readers only. |
| `RangeToggle` | One choice out of two or three short ones, as neutral segments: a chart's range, the uplink MAC mode. |
| `GroupHeading` | The only subheading: an `h3` that names a group inside a section. Heading levels never skip. |
| `Columns` | Two columns of sections (`first`, `second`), one below the other where the page is narrow. |
| `StatStrip` / `Stat` | A few key figures side by side on one surface (Resources, the System facts): quiet label, loud value, optional detail. |
| `ServiceRow` | One service on the Services overview: name and purpose left, state and actions right (below on phones). |
| `SignalIcon` | WiFi strength as arcs, beside the dBm value. |
| `Notice` | A page-level message: a tone (`info`, `ok`, `warn`, `danger`) with its icon, an optional `title`, the text and optional `actions` (right of the text from `sm`, below it on phones). `info` and `ok` are `role="status"`; `warn` and `danger` are `role="alert"` unless the caller passes a calmer role. Page-level messages always use `Notice`, never the raw shadcn `Alert` or the `.status` chip classes. |
| `InfoTip` | A small info button that opens a popover with the longer explanation, by click, tap or keyboard (never hover only). `Section` and `SettingsRow` place one through their `info` prop. Visible descriptions stay to one short line (about 80 characters); longer explanation goes in an `InfoTip`. |
| `EmptyState` | (built from `Empty`) "Nothing here yet" content: icon, title, one line that says how to fill it, and optionally the add action. A failed load is never empty: `LoadState` shows that. |

### Width

Pages use the width of the screen, up to `max-w-[88rem]` (1408 px), centred
([ADR 0051](adr/0051-page-columns.md)). Three layouts:

- **Split** (default): sections of rows and short forms stand in two independent `Columns`. Each column
  has one topic and keeps its own height; nothing is stretched. The most used section is top left.
- **Full width**: tables, logs and charts (Clients, Remote access, WireGuard, Access, Logs, the tables
  of Diagnostics, History). SQM is one section with its fields in two columns.
- **Dashboard**: the network map with VPN and Resources beside it, History below.

Below 896 px of content (phones, narrow windows) everything is one column, first column first. Give
sections that start a row beside each other a one-line description each, so their surfaces line up. A page
has at most one filled button. Layout inside the page asks the container (`@4xl/page:`), not the viewport.

- **Fields** have a fixed width in the row's control slot (`w-28` for numbers and times, `w-64`
  for names, addresses and keys); they never stretch with the section.
- A page whose subject can be switched on or off carries that switch, its state chip and its
  one main action in the **page header** (WireGuard: tunnel; Tailscale: on/off plus Log in or
  Log out; AdGuard Home: running). WireGuard and Tailscale render the switch and its chip as one
  `HeaderToggle`, AdGuard Home and SQM too. No card repeats them; cards hold only what adds to it.
- A section about one thing that is on or off (IPv6, night mode) is one row with the switch. A switch for
  everything a section lists (all LEDs) sits in the section's title line.

### Patterns

- **Lists** are a shadcn `Table` inside a `Section`. The add action sits in the section's
  `actions` and opens a `Dialog`. Row actions (edit, activate, remove) are a `⋯`
  `DropdownMenu` at the row end; a row whose only action is remove shows it as a ghost icon
  button with a screen-reader label. The one action a row exists for (Join a saved uplink, Use a
  profile) stays visible before the menu and is missing on the row already in use. A list with no rows shows `EmptyState`. No separate
  "import" or "add" card.
- **Settings that apply on their own** are a `SettingsRow` with a `Switch`, `Select` or short
  field; the change applies at once and reports through `notify` or `transactionToast`. A
  switch already says on or off: no status chip next to it.
- **Edit forms** (several fields saved together: DHCP server, device settings, LED
  schedule) are `SettingsRow`s with the one Save in the section `footer`, which slides
  in once a field differs from the router and leaves when it is saved or undone. An order or a
  selection that applies on request (the uplinks' order, failover) does the same with its Apply. A credential form
  (change password) keeps its fields stacked at `max-w-sm`, as password managers expect.
- **Secrets** (passwords, keys, tokens; typed or shown) use `SecretInput`: dots until the eye button shows
  the characters, hidden again on submit and when the dialog closes. Copy works while hidden.
- **Dialogs** are for adding, editing a list item, a form that is rarely opened (data budget) and
  confirming (`ConfirmDialog`); never for a single toggle or field on its own. What a list row needs
  once (an uplink's WAN settings, MAC address, phones and drivers) counts as editing the item: the
  row opens it, and a value that is not the default shows on the row.
- **A guarded change outlives its dialog.** The transaction belongs to a component that stays on the
  page (`createGuardedTxn` stops with its owner). The dialog closes once the change starts, because
  Keep and Roll back are in the toast; a refusal opens it again with the edits (`WANDialog`).
- **Buttons:** the page and section actions are `outline` (with a leading icon for add);
  `default` (filled) is only the submit of a dialog or form, and at most one main action in the page header; external pages (LuCI, AdGuard
  Home) are `ghost` with a trailing external-link icon; danger actions use `destructive`, sit
  last and still ask through `ConfirmDialog`. Text is never a bare link inside a row: use
  `LinkRow` or a button.
- **Disabled** controls say why next to them ("Connect the tunnel first").

### Status chips

One vocabulary (`Status.svelte`), always with text, never colour alone. Only `warn` and `danger`
are filled chips; every other tone is a coloured dot and plain text, so a filled chip always means
"look here".

| Tone | Means | Examples |
|---|---|---|
| `ok` | working as wanted | Active, Running, Connected, Online |
| `info` | ready or in progress, no action needed | Standby, Connecting, 2 updates |
| `warn` | needs attention | Login required, Incomplete, Bypasses the VPN |
| `danger` | failed | Error, No handshake, Offline |
| `neutral` | off, not in use or chosen by the user | Off, Down (an unused uplink), Not installed, Blocked |
| `stale` | last known value, refreshing | Stale |

A chip appears only when it adds something the control next to it does not say. A plain fact is
muted text beside the name (zone, "Managed in LuCI") or, where it must stand out in a list, an
outline `Badge` (Reserved IP, NAT). A problem that needs an explanation or an action is a `Notice`.

Scale, applied by these components and the shell:

- Shell padding `p-4`, `md:px-8 md:py-10`.
- The page root is `flex flex-col gap-8`; a section's title and surface are `gap-3` apart, content on the surface `gap-4`; a `SettingsRow` is `py-3`.
- `h1` `text-xl font-semibold`; `Section` `h2` `text-[0.9375rem] font-semibold`; `GroupHeading` `text-sm font-medium text-muted-foreground`; descriptions `text-sm text-muted-foreground`.
- Greys are neutral; colour is for status and the one primary action.
- Below `sm` (640 px) everything stacks; from `sm` rows and headers sit side by side.

A single-section page gives its section a title that does not repeat the page title.

### Motion

Motion shows what a change did: a moved row slides to its new place, details unfold, Save slides in,
a new page fades in. 160 ms, options from `motion()` (`web/src/lib/ui/motion.ts`), off with
`prefers-reduced-motion`. It never delays input, and live data does not animate, except the
traffic dots on the network map.

## Navigation

Sidebar only (behind the menu button below 900 px), every top-level entry with an icon, dimmer than the content; the open page has a
neutral fill. The theme button and the menu sit beside the logo; narrower windows get them in a top bar. Everyday pages first:

- Dashboard
- **Internet**: how the router gets online. One **Uplinks** list (Ethernet, WiFi, USB
  tethering) in the preferred order: state and everyday action on the row (Disconnect, Add as uplink,
  Stop using), arrows for the order (the uplink priority), a settings button for the rest, failover
  and its uplinks below
  ([ADR 0052](adr/0052-one-uplinks-list.md)). `uplink-rows.ts` decides what a row says. Beside it the
  saved WiFi uplinks and one line of data usage. Connect to WiFi is a dialog.
  ▸ Data usage (budget, totals, uptime log, daily charts)
- **WiFi**: the networks the router offers. Access points, guest network, schedule. Share on a
  network that is on opens its QR code and password (dots until shown).
- **VPN** ▸ WireGuard · Tailscale
- Clients
- **Services** ▸ one page per installed service that has settings here (AdGuard Home, SQM)
- **Network** ▸ LAN (address, IPv6, DHCP server, DNS names) · Remote access (port forwards, dynamic DNS) · Diagnostics
  (tools, interfaces, firewall zones)
- **System** ▸ Hardware · Logs · Firmware (Travo and OpenWrt updates, firmware upgrade, factory
  reset) · Access

A group label that has an overview page (VPN, Services, System) opens it; the overview is not
repeated as a child. Network has no overview: its label only expands, and `#/network` opens LAN. Old paths
(`#/network/wan`, `#/network/dhcp`, `#/system/updates`, `#/system/reset`, `#/system/leds`,
`#/system/tokens`) open their new page.
The chevron is its own 32 px button and only expands or collapses. A child route expands its
parent. The tree lives in `router.ts` (`NAV_GROUPS`, `GROUP_OVERVIEW`); open groups are stored
under `nav:v2`.

Routing is SvelteKit's hash router ([ADR 0042](adr/0042-sveltekit-hash-router.md)). A page is a
folder under `web/src/routes/` whose `+page.svelte` renders its component from
`web/src/lib/pages/`; add the folder's id to `ROUTE_LIST` (`router.ts`, the type check fails
otherwise) and, for the nav, to `NAV_GROUPS` or the shell's entries. Links use `href(route)`,
typed by Kit's route ids. The `reroute` hook (`web/src/hooks.ts`, `routeFor`) shows old paths
on their new page and unknown paths on the dashboard without changing the address. The shell
(`+layout.svelte`) runs the auth guard (`guard()`), remembers where a signed-out visit was going
(`session.returnTo`) and owns the dashboard stream.

- **VPN overview:** a `LinkRow` per VPN with the current state as hint (WireGuard carries the
  tunnel switch; Tailscale its on/off switch when installed, otherwise "Not installed · Open to
  install"), then the traffic rules as rows: kill switch (switch), split tunnel (value
  and an Edit dialog), VPN DNS (state and a check; amber when the tunnel is up and lookups leave
  through the uplink).
- **WireGuard:** while the tunnel is on, a strip with the profile in use, last handshake, data and
  uptime; then the profile table with Add profile (dialog: paste or file), Use and row menus. Use
  selects while the tunnel is off and restarts a running tunnel with the profile (confirm, then the
  guarded change); the button then says Switch. "In use" is the running profile, "Selected" one that is not running; if they
  differ, a notice offers both ways out.
- **Clients:** one table; a WiFi device shows its current speed and the total since it joined, a LAN
  device "Not measured". The device you are using is marked and has no Block or Disconnect.
- **Tailscale:** status, login and options. Target: off until the user switches it on here (the
  package's post-install start undone by the install flow). A change that failed or was
  interrupted shows "Last change unfinished" here, on the VPN overview and on the dashboard, and
  leaves the controls usable for the retry; a running change locks them.
- **Services overview:** a row per service, installed ones first (status and one action:
  Configure for AdGuard Home and SQM, or Open in LuCI for services without a page here), then Available with
  Install. A service page leaves the nav when its package is absent (a failed check is not
  absent).
- **SQM:** on/off in the page header; essential queue settings form (uplink interface, download/upload kbit/s, qdisc,
  script, link layer adaptation and per-packet overhead) saved together via the section footer,
  with a secondary Open in LuCI link in the page header for advanced options.
- **System overview:** a fact strip (model, OpenWrt, uptime, Travo version), the device settings
  form and details. Restart and the app version are only in the header menu.
- **Hardware:** the LEDs and buttons the router really has (read from sysfs and the device
  tree; storage-activity LEDs stay with the kernel), each LED by a readable name with the kernel
  name as hint, a switch per LED and one for all, night mode with its dark window, the side switch
  action (applies on change).
- **Access:** API tokens and SSH keys, both as lists; Change password in the header opens a
  dialog.
- **Logs:** one line per entry (time, level, process, message cut off; click expands), a
  fixed-height scroll area inside the card, filters that apply while typing, the privacy note.

## Dashboard network map

`TopologyDiagram.svelte` draws `topologyModel()` (`web/src/lib/topology.ts`) in the original
Travo look: the router tile in the exact middle, uplinks (wan, wwan, usbtether) and client counts
at the same distance left and right of it, thin curved links between them. Icons and links share
one coordinate system, so every link ends in an icon centre. Under the router tile: hostname,
model and `MapBadge`s: square-cornered
outline badges with a one-word label (Internet, VPN, Tailscale when installed, IPv6 once its
setting is read). The colour is the state: green on, grey off, amber only for a problem
(captive portal, offline). The state is in the tooltip and for screen readers, so colour is
never the only signal. Each badge links to its page. DOM and tab order: sources, router, clients.

- Shown at every width; the width of the map (container query) decides how much text it carries.
  The rest is always in the details of a node.

  | Map width | Text |
  |---|---|
  | below 34rem (phones) | under the icons: Ethernet / WiFi / USB, state (the network name instead of "Active"), client counts; router badges one per row |
  | from 34rem | beside the icons, plus network or address, rates, router model |
  | from 42rem | plus band and signal of the uplink, WiFi clients per band (narrower: on the Clients page) |

- `e2e/network-map.spec.ts` checks centring, equal distances, cut and overlapping text from 320 px.
- The sidebar starts at 900 px, so the map beside it is never narrower than 34rem; below it is behind
  the menu button.
- Hovering or focusing an uplink or the router opens its details (`MapDetails.svelte`: uplink:
  protocol, network, band, signal, address, gateway, traffic; router: model, uptime, memory) with a
  link to its settings page. Touch has no hover: a tap opens the details instead of the page.
- Active is the uplink that carries the traffic (`uplink_interface`), also below a full VPN tunnel that
  holds the default route. A check that failed inside the tunnel blames no uplink.
- The client counts have no details; they link to the Clients page.
- Link per uplink state: active solid `ok` (solid `warn` with "No internet" or
  "Login needed" when the internet check says so), standby dashed `info`, down and unknown dashed faint
  `neutral`, not set up muted without a link. Every state also has text; no state animates on
  push. Links are `aria-hidden`; the `figure` carries a hidden text summary.
- Dots run along the active link while its uplink moves at least 8 kbit/s and the reading is current;
  with reduced motion they stand still.
- One row of marks at the top right for the whole map: "Incomplete" when the client list is partial, one
  "Last known value" when any part is old. Uplinks or clients whose first read
  failed get an error line with Retry above the map.
- Stale is per part: an uplinks or connectivity failure dims the sources, a throughput failure
  only the rates, connectivity or VPN the router, clients the client counts. A failed clients
  read shows Unknown, never 0.

Beside the map, below it on narrow windows: VPN (the WireGuard tunnel with its guarded toggle; below its state the
profile it runs, or the selected one while it is off, and "Kill switch off"
when that lets traffic leak; Tailscale with its on/off switch when installed) and Resources (memory, storage, CPU load, uptime, the daemon's low-memory warning).
While the kill switch is on without a connected tunnel, a notice above the map says that LAN devices have no internet and turns the VPN on;
the client links and counts on the map are then `warn` with "No internet".
The client links are `warn` whenever the router has no internet; the text stays with the cause (uplink or kill switch).
The hotel login, a missing uplink and "No internet" go before that notice: the tunnel cannot come up without them, and their card names the kill switch too.
History follows below; phones show one chart at a time, picked from a list. The page header holds Connect to WiFi as an outline action.

## Page rules

- Dark by default without a flash (stored choice can switch to light), English via Paraglide. No CDN or external fonts: the router is often offline.
- Call only the generated API client; no hand-typed endpoints.
- Size report (`web/scripts/size-report.mjs`): prints shell, total and per-chunk gzip sizes on every build with no enforced limit ([ADR 0036](adr/0036-no-ui-size-limits.md)). One chunk per route ([ADR 0004](adr/0004-frontend-stack.md)), except `uplot` loaded on demand by `TimeSeriesChart` ([ADR 0038](adr/0038-uplot-history-charts.md)). Run `mise run analyze` before arguing about a library's size.
- `stale` shows the last known value dimmed and marked; never blank a known value. A failed request never renders as "absent".
- One page scroll container. Live charts do not animate on push and state the window they retain; rates in bits, at most two integer digits, unit per direction.
- The logo (`web/src/lib/assets/logo.webp`, favicon `web/static/favicon.png`) is the original Travo logo, used with the operator's permission (image asset, not code, so ADR 0001 does not apply). Shown in the sidebar, phone sheet, and above the login/setup card.
- Errors name the cause. "Rolled back" is shown only when it is true.
