export type LoadStatus =
  | { state: 'loading' }
  | { state: 'error'; message: string }
  | { state: 'ready' };

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
