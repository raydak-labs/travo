import { onDestroy } from 'svelte';
import './api/client';
import { confirmTransaction, getTransaction, rollbackTransaction, type TxnBody } from './api/gen';
import { m } from './paraglide/messages.js';
import { type TxnPhase, transactionToast } from './ui/transaction-toast.svelte';

export type GuardedTxnOptions<T = void> = {
  submit: (input: T, signal: AbortSignal) => Promise<{ data?: TxnBody; error?: { code?: string } }>;
  refusal: (code: string | undefined) => { message?: string; error?: string };
  confirmed: () => string;
  /** Receives the settled answer: a feature may name why its probe rolled back. */
  rolledBack: (result: TxnBody) => string;
  /** Undone at once because the check after applying failed; defaults to `rolledBack`. */
  checkFailed?: () => string | undefined;
  rollbackFailed: () => string;
  /** Request failed without an answer; defaults to the generic transaction error. */
  failed?: () => string;
  /** The transaction vanished before it settled; defaults to the generic unknown-result error. */
  unknown?: () => string;
};

/**
 * One guarded transaction: request, poll the transaction, confirm or roll back.
 * `refresh` reloads authoritative status after every settled outcome, and after a refusal, where
 * `settled` is false: nothing was applied, so what the user entered can stay.
 */
export function createGuardedTxn<T = void>(
  refresh: (settled: boolean) => unknown,
  options: GuardedTxnOptions<T>,
) {
  const request = new AbortController();
  let applying = $state(false);
  let settling = $state(false);
  let transaction = $state<TxnBody>();
  // performance.now() time the confirm window closes; set when a new transaction arrives.
  let deadline = $state(0);
  let message = $state('');
  let error = $state('');
  let checkFailed = false;
  let statusPoll: AbortController | undefined;
  // Polling starts with the first request: no transaction can be open before it.
  let timer: ReturnType<typeof setInterval> | undefined;
  const open = $derived(transaction?.state === 'pending' || transaction?.state === 'restoring');
  const busy = $derived(applying || settling || open);

  function accept(result: TxnBody) {
    if (result.state === 'pending' && transaction?.id !== result.id) {
      deadline = performance.now() + result.window_seconds * 1000;
    }
    // Not pending in the first answer: its own check failed, nobody asked for it to be undone.
    if (transaction === undefined) checkFailed = result.state !== 'pending';
    transaction = result;
    if (result.state === 'confirmed') message = options.confirmed();
    if (result.state === 'rolled_back') {
      message = (checkFailed && options.checkFailed?.()) || options.rolledBack(result);
    }
    if (result.state === 'rollback_failed') error = options.rollbackFailed();
    if (result.state !== 'pending' && result.state !== 'restoring') void refresh(true);
  }

  async function run(...args: T extends void ? [] : [input: T]) {
    if (busy || request.signal.aborted) return;
    timer ??= setInterval(() => void poll(), 2000);
    applying = true;
    transaction = undefined;
    message = '';
    error = '';
    try {
      const response = await options.submit(args[0] as T, request.signal);
      if (request.signal.aborted) return;
      if (response.data) accept(response.data);
      else {
        const refusal = options.refusal(response.error?.code);
        message = refusal.message ?? '';
        error = refusal.error ?? '';
        void refresh(false);
      }
    } catch {
      if (!request.signal.aborted) error = (options.failed ?? m.txn_failed)();
    } finally {
      applying = false;
    }
  }

  async function poll() {
    if (statusPoll || settling || !open || !transaction) return;
    const id = transaction.id;
    const current = new AbortController();
    statusPoll = current;
    const timeout = setTimeout(() => current.abort(), 4000);
    try {
      const response = await getTransaction(id, { signal: current.signal });
      if (current.signal.aborted || statusPoll !== current || transaction?.id !== id) return;
      if (response.data) accept(response.data);
      else if (response.response?.status === 404) {
        transaction = undefined;
        error = (options.unknown ?? m.txn_unknown_result)();
        void refresh(true);
      }
    } catch {
      // A failed status read gives no evidence about the transaction outcome.
    } finally {
      clearTimeout(timeout);
      if (statusPoll === current) statusPoll = undefined;
    }
  }

  async function settle(confirm: boolean) {
    if (settling || transaction?.state !== 'pending') return;
    settling = true;
    statusPoll?.abort();
    statusPoll = undefined;
    try {
      const operation = confirm ? confirmTransaction : rollbackTransaction;
      const response = await operation(transaction.id, { signal: request.signal });
      if (request.signal.aborted) return;
      if (response.data) accept(response.data);
      else if (response.error?.code === 'restoring' || response.error?.code === 'rollback_failed') {
        accept({ ...transaction, state: response.error.code });
      }
    } catch {
      // Resume polling after a failed command.
    } finally {
      settling = false;
    }
  }

  function stop() {
    clearInterval(timer);
    statusPoll?.abort();
    request.abort();
  }

  return {
    get applying() {
      return applying;
    },
    get settling() {
      return settling;
    },
    get transaction() {
      return transaction;
    },
    get deadline() {
      return deadline;
    },
    get message() {
      return message;
    },
    get error() {
      return error;
    },
    get busy() {
      return busy;
    },
    run,
    settle,
    poll,
    stop,
  };
}

export type GuardedTxn<T = void> = ReturnType<typeof createGuardedTxn<T>>;

type ControlView = Pick<
  GuardedTxn<unknown>,
  'applying' | 'settling' | 'transaction' | 'deadline' | 'message' | 'error'
>;

/** What the transaction toast shows for a guarded change; `applying` names the running step. */
export function controlPhase(control: ControlView, applying: string): TxnPhase {
  const state = control.transaction?.state;
  if (control.applying) return { phase: 'applying', text: applying };
  if (state === 'pending') {
    return { phase: 'pending', deadline: control.deadline, settling: control.settling };
  }
  if (state === 'restoring') return { phase: 'restoring', text: m.txn_restoring() };
  if (control.error) return { phase: 'done', tone: 'error', text: control.error };
  if (control.message) {
    return {
      phase: 'done',
      tone: state === 'confirmed' ? 'success' : 'info',
      text: control.message,
    };
  }
  return { phase: 'idle' };
}

export function attachGuardedTxn<T>(id: string, control: GuardedTxn<T>, applying: () => string) {
  transactionToast(
    id,
    () => controlPhase(control, applying()),
    (ok) => void control.settle(ok),
  );
  onDestroy(() => control.stop());
}
