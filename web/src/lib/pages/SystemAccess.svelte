<script lang="ts">
import KeyRound from '@lucide/svelte/icons/key-round';
import Plus from '@lucide/svelte/icons/plus';
import Trash2 from '@lucide/svelte/icons/trash-2';
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import { FieldError, FieldLegend, FieldSet } from '#lib/components/ui/field';
import Input from '#lib/components/ui/input/input.svelte';
import Label from '#lib/components/ui/label/label.svelte';
import * as RadioGroup from '#lib/components/ui/radio-group';
import * as Table from '#lib/components/ui/table';
import type { ApiTokenCreated, Token } from '../api/gen';
import { getGetApiTokensQueryKey } from '../api/gen';
import {
  createToken,
  fetchTokens,
  revokeToken,
  type TokenScope,
  tokenError,
  tokenName,
} from '../api/tokens';
import { m } from '../paraglide/messages.js';
import { apiMutation, apiQuery, loadView } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import LoadState from '../ui/LoadState.svelte';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import PasswordDialog from './PasswordDialog.svelte';
import SystemSSHKeysCard from './SystemSSHKeysCard.svelte';
import TokenSecretDialog from './TokenSecretDialog.svelte';

const tokens = apiQuery(() => getGetApiTokensQueryKey(), fetchTokens);
let name = $state('');
let scope = $state<TokenScope>('read');
let failure = $state<string>();
let created = $state<ApiTokenCreated>();
const confirm = createConfirm();
const formId = $props.id();
let creating = $state(false);

const createMutation = apiMutation<
  { valid: string; scope: TokenScope },
  { created: ApiTokenCreated }
>({
  fn: (vars) => createToken(vars.valid, vars.scope),
  invalidate: [getGetApiTokensQueryKey()],
  onSuccess: (data) => {
    name = '';
    scope = 'read';
    creating = false;
    created = data.created;
  },
});

const revokeMutation = apiMutation({
  fn: (token: Token) => revokeToken(token.id),
  success: (_data, token) => m.tokens_revoked({ name: token.name }),
  invalidate: [getGetApiTokensQueryKey()],
  invalidateOnError: true,
});

const busy = $derived(createMutation.isPending || revokeMutation.isPending);

function openCreate() {
  name = '';
  scope = 'read';
  failure = undefined;
  creating = true;
}

const scopes: { value: TokenScope; label: () => string; hint: () => string }[] = [
  { value: 'read', label: () => m.tokens_scope_read(), hint: () => m.tokens_scope_read_hint() },
  { value: 'admin', label: () => m.tokens_scope_admin(), hint: () => m.tokens_scope_admin_hint() },
];

function scopeLabel(value: TokenScope): string {
  return value === 'admin' ? m.tokens_scope_admin() : m.tokens_scope_read();
}

function createdLabel(iso: string): string {
  const date = new Date(iso);
  return Number.isNaN(date.getTime())
    ? iso
    : date.toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
}

function create(event: SubmitEvent) {
  event.preventDefault();
  if (busy) return;
  const valid = tokenName(name);
  if (!valid) {
    failure = tokenError('invalid_request');
    return;
  }
  failure = undefined;
  createMutation.mutate({ valid, scope });
}

async function revoke(token: Token) {
  if (busy) return;
  const ok = await confirm.ask({
    title: m.tokens_revoke_title({ name: token.name }),
    description: m.tokens_revoke_body(),
    action: m.tokens_revoke(),
    tone: 'danger',
  });
  if (ok) revokeMutation.mutate(token);
}
</script>

<div class="flex flex-col gap-8">
  <PageHeader title={m.nav_system_access()} description={m.system_access_description()}>
    {#snippet actions()}<PasswordDialog />{/snippet}
  </PageHeader>

      <Section title={m.tokens_yours()} description={m.tokens_short()} info={m.tokens_intro()}>
        {#snippet actions()}
          <Button variant="outline" size="sm" type="button" disabled={busy} onclick={openCreate}><Plus aria-hidden="true" />{m.tokens_create()}</Button>
        {/snippet}
        <LoadState {...loadView(tokens)}>
          {#if tokens.data?.length === 0}
            <EmptyState icon={KeyRound} title={m.tokens_empty()} text={m.tokens_empty_text()} />
          {:else if tokens.data}
            <Table.Root aria-label={m.tokens_title()}>
              <Table.Header>
                <Table.Row>
                  <Table.Head>{m.tokens_name()}</Table.Head>
                  <Table.Head>{m.tokens_scope_label()}</Table.Head>
                  <Table.Head class="max-sm:hidden">{m.tokens_created()}</Table.Head>
                  <Table.Head class="w-12"><span class="sr-only">{m.table_actions()}</span></Table.Head>
                </Table.Row>
              </Table.Header>
              <Table.Body>
                {#each tokens.data as token (token.id)}
                  <Table.Row>
                    <Table.Cell class="font-medium break-all whitespace-normal">{token.name}</Table.Cell>
                    <Table.Cell>{scopeLabel(token.scope)}</Table.Cell>
                    <Table.Cell class="text-muted-foreground max-sm:hidden">{createdLabel(token.created_at)}</Table.Cell>
                    <Table.Cell class="text-right">
                      <Button variant="ghost" size="icon" type="button" disabled={busy}
                        aria-label={m.tokens_revoke_name({ name: token.name })}
                        onclick={() => revoke(token)}><Trash2 aria-hidden="true" size={16} /></Button>
                    </Table.Cell>
                  </Table.Row>
                {/each}
              </Table.Body>
            </Table.Root>
          {/if}
        </LoadState>
      </Section>

      <SystemSSHKeysCard />
</div>

<Dialog.Root bind:open={creating}>
  <Dialog.Content portalProps={{ disabled: typeof window === 'undefined' }}>
    <Dialog.Header>
      <Dialog.Title level={2}>{m.tokens_new()}</Dialog.Title>
      <Dialog.Description>{m.tokens_intro()}</Dialog.Description>
    </Dialog.Header>
    <form id={formId} class="flex flex-col gap-4" onsubmit={create}>
      <div class="grid gap-2">
        <Label for="{formId}-name">{m.tokens_name()}</Label>
        <Input id="{formId}-name" bind:value={name} required maxlength={256} autocomplete="off" disabled={busy}
          placeholder={m.tokens_name_hint()} />
      </div>
      <FieldSet class="gap-3">
        <FieldLegend variant="label">{m.tokens_scope_label()}</FieldLegend>
        <RadioGroup.Root bind:value={() => scope, (next) => (scope = next as typeof scope)} disabled={busy} aria-label={m.tokens_scope_label()}>
          {#each scopes as option (option.value)}
            <Label class="items-start font-normal">
              <RadioGroup.Item value={option.value} aria-describedby="{formId}-{option.value}" />
              <span class="grid gap-1">
                <span class="font-medium">{option.label()}</span>
                <span id="{formId}-{option.value}" class="leading-normal text-muted-foreground">{option.hint()}</span>
              </span>
            </Label>
          {/each}
        </RadioGroup.Root>
      </FieldSet>
      {#if failure}
        <FieldError>{failure}</FieldError>
      {/if}
    </form>
    <Dialog.Footer>
      <Button variant="outline" type="button" onclick={() => { creating = false; }}>{m.dialog_cancel()}</Button>
      <Button type="submit" form={formId} disabled={busy}>{busy ? m.tokens_creating() : m.tokens_create()}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>

<TokenSecretDialog {created} close={() => { created = undefined; createMutation.reset(); }} />

<ConfirmDialog {confirm} />
