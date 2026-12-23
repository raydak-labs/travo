<script lang="ts">
import type { StatusKind } from './status';

// The dot of a Status in front of running text; the text itself names the state.
let { kind }: { kind: StatusKind } = $props();
const colour: Record<StatusKind, string> = {
  ok: 'bg-ok',
  info: 'bg-info',
  warn: 'bg-warn',
  danger: 'bg-danger',
  neutral: 'bg-muted-foreground',
  stale: 'bg-muted-foreground',
};
</script>

<span aria-hidden="true" data-kind={kind} class="mr-1.5 inline-block size-1.5 rounded-full align-middle transition-colors {colour[kind]}"></span>
