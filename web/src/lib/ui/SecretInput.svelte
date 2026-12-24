<script lang="ts">
import Eye from '@lucide/svelte/icons/eye';
import EyeOff from '@lucide/svelte/icons/eye-off';
import type { ComponentProps } from 'svelte';
import * as InputGroup from '#lib/components/ui/input-group';
import { m } from '../paraglide/messages.js';

// Every password, key and token field: dots until the eye button shows the characters. Give it an
// id and a `<Label for>`; a wrapping label would take the button's name too.
let {
  ref = $bindable(null),
  value = $bindable(''),
  disabled = false,
  class: className,
  inputClass,
  ...rest
}: Omit<ComponentProps<typeof InputGroup.Input>, 'type' | 'value' | 'files'> & {
  id: string;
  value?: string;
  inputClass?: string;
} = $props();

let shown = $state(false);

// Hidden again on submit: password managers save only hidden fields.
$effect(() => {
  const form = ref?.closest('form');
  const hide = () => {
    shown = false;
  };
  form?.addEventListener('submit', hide);
  return () => form?.removeEventListener('submit', hide);
});
</script>

<InputGroup.Root class={className}>
  <InputGroup.Input {...rest} {disabled} type={shown ? 'text' : 'password'} autocapitalize="off" spellcheck={false}
    class={inputClass} bind:ref bind:value />
  <InputGroup.Addon align="inline-end">
    <InputGroup.Button size="icon-xs" {disabled} aria-controls={rest.id} aria-label={shown ? m.secret_hide() : m.secret_show()}
      class="relative pointer-coarse:after:absolute pointer-coarse:after:-inset-2 pointer-coarse:after:content-['']"
      onclick={() => (shown = !shown)}>
      {#if shown}<EyeOff aria-hidden="true" />{:else}<Eye aria-hidden="true" />{/if}
    </InputGroup.Button>
  </InputGroup.Addon>
</InputGroup.Root>
