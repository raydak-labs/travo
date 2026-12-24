# 0051 Pages use two independent columns; motion explains a change

Status: accepted (#455)

## Context

Settings cards stood two or three per row, stretched to equal height: unequal content left large
empty areas and every card had the same weight. One centred column (as in Linear's settings and T3
Code) fixed that but wasted most of a desktop screen and made Internet eight sections long.
Wireframes of three layouts (independent columns, titles in a left rail, main column with aside)
were compared at 1440 and 1920 px: the rail stays as long as one column, the aside leaves a dead
gutter below it.

## Decision

- **Split by content.** Sections of rows and short forms stand in two independent columns
  (`Columns`), assigned by hand, one topic per column. Tables, logs and charts are full width. The
  dashboard puts the status sections beside the map. Up to 1408 px; one column on phones.
- **No stretched sections.** A column keeps its own height; `CardGrid` is gone. The network map is the
  exception: it fills the height beside it. No masonry: sections must not jump when content loads.
- **Titles stand on the page**, one surface with hairline dividers holds the rows.
- **Neutral greys.** Colour marks status and the one primary action. The sidebar is dimmer than the
  content; on desktop the shell has no top bar.
- **One uplink list.** Uplink priority owns the order and shows which uplinks failover uses. The API
  already keeps both in step ([0018](0018-mwan3-failover.md) "Configurable uplink priority").
- **Save appears with the first edit** and leaves when it is saved or undone.
- **Motion explains, never decorates.** 160 ms, and only for a moved row, unfolding content, the
  Save footer and a page change. Off with `prefers-reduced-motion`. Live data does not animate,
  except the dots on the network map's active link: they are the traffic indicator where a phone has no
  room for the rate.

## Consequences

- Column ends are ragged. If one column is usually more than about 1.5 times the other, move a
  section or use the full width.
- Components adapt to their container (`@container/page`, `@container/section`), so a section works
  in either layout.
- Svelte transitions do not see the reduced-motion CSS rule, so they take their options from
  `motion()` in `web/src/lib/ui/motion.ts`.
