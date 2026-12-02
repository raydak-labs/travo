<script lang="ts">
import * as Field from '#lib/components/ui/field';
import Input from '#lib/components/ui/input/input.svelte';

let {
  id,
  label,
  value = $bindable(''),
  autocomplete,
  error = null,
}: {
  id: string;
  label: string;
  value?: string;
  autocomplete: 'current-password' | 'new-password';
  error?: string | null;
} = $props();
</script>

<Field.Field data-invalid={error ? 'true' : undefined} class="gap-1">
  <Field.Label for={id}>{label}</Field.Label>
  <Input
    {id}
    type="password"
    name={id}
    {autocomplete}
    required
    bind:value
    aria-invalid={error ? 'true' : undefined}
    aria-describedby={error ? `${id}-error` : undefined}
  />
  {#if error}<Field.Error id="{id}-error">{error}</Field.Error>{/if}
</Field.Field>
