<script lang="ts" generics="T extends string">
import * as ToggleGroup from '#lib/components/ui/toggle-group';

// One choice out of two or three short ones: a chart's range, a mode. The selected segment stays
// neutral; one is always selected (a click on it is ignored).
let {
  label,
  value = $bindable(),
  options,
  disabled = false,
}: {
  label: string;
  value: T;
  options: { value: T; label: string }[];
  disabled?: boolean;
} = $props();
</script>

<ToggleGroup.Root
  type="single"
  size="sm"
  spacing={1}
  aria-label={label}
  {disabled}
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
