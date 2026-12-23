<script lang="ts" generics="T extends string">
import * as ToggleGroup from '#lib/components/ui/toggle-group';

// The segmented range switch of a chart card. It changes the view, not the router, so the
// selected segment stays neutral; one range is always selected (a click on it is ignored).
let {
  label,
  value = $bindable(),
  options,
}: { label: string; value: T; options: { value: T; label: string }[] } = $props();
</script>

<ToggleGroup.Root
  type="single"
  size="sm"
  spacing={1}
  aria-label={label}
  class="rounded-md bg-muted p-0.5"
  bind:value={
    () => value,
    (next) => {
      if (next) value = next as T;
    }
  }
>
  {#each options as option (option.value)}
    <ToggleGroup.Item
      value={option.value}
      class="h-7 text-muted-foreground data-[state=on]:bg-card data-[state=on]:text-foreground data-[state=on]:shadow-xs"
      >{option.label}</ToggleGroup.Item
    >
  {/each}
</ToggleGroup.Root>
