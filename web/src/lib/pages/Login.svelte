<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import logo from '../assets/logo.webp';
import { type AuthMessage, loginMessage, setupMessage } from '../auth-messages';
import { m } from '../paraglide/messages.js';
import { session } from '../session.svelte';
import FormMessage from '../ui/FormMessage.svelte';
import PasswordField from '../ui/PasswordField.svelte';
import Section from '../ui/Section.svelte';

let password = $state('');
let pending = $state(false);
let failure = $state<AuthMessage | null>(null);
// A setup whose session the browser refused lands here; the next login attempt clears it.
const message = $derived(
  failure ?? (session.setupNotice ? setupMessage(session.setupNotice) : null),
);

async function submit(event?: SubmitEvent) {
  event?.preventDefault();
  failure = null;
  pending = true;
  const result = await session.login(password);
  pending = false;
  // Success and setup_required change the session state; the shell's guard effect (+layout.svelte) navigates.
  if (!result.ok && result.code !== 'setup_required') failure = loginMessage(result.code);
}
</script>

<div class="mx-auto w-full max-w-md pt-6 md:pt-12">
<div class="mb-6 flex flex-col items-center gap-2">
  <img src={logo} alt="" class="size-20" />
  <span class="text-xl font-semibold">{m.app_name()}</span>
</div>
<Section title={m.login_title()}>
  <form class="flex flex-col gap-4" onsubmit={submit}>
    <PasswordField
      id="login-password"
      label={m.login_password()}
      autocomplete="current-password"
      bind:value={password}
      error={message?.field === 'password' ? message.text : null}
    />
    {#if message && message.field === null}
      <FormMessage message={message} retry={() => submit()} />
    {/if}
    <div>
      <Button variant="default"
        type="submit"
        disabled={pending}

      >
        {m.login_submit()}
      </Button>
    </div>
  </form>
</Section>
</div>
