<script lang="ts">
import type { HTMLTableAttributes } from 'svelte/elements';
import { cn, type WithElementRef } from '#lib/utils.js';

let {
  ref = $bindable(null),
  class: className,
  children,
  ...restProps
}: WithElementRef<HTMLTableAttributes> = $props();
</script>

<!-- The right padding holds the touch area of a button in the last column, which else counts as overflow. -->
<div data-slot="table-container" class="relative -mr-1 overflow-x-auto pr-1">
	<table bind:this={ref} data-slot="table" class={cn("w-full caption-bottom text-sm", className)} {...restProps}>
		{@render children?.()}
	</table>
</div>
