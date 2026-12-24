export type CopyDeps = {
  clipboard?: Pick<Clipboard, 'writeText'>;
  /** Selects the visible text and runs the legacy copy command; false when the browser refused. */
  selectAndCopy: () => boolean;
};

/**
 * Copies text. The admin UI is usually plain http on the LAN, which is not a secure context, so
 * `navigator.clipboard` is often missing: fall back to selecting the field and the copy command.
 */
export async function copyText(text: string, deps: CopyDeps): Promise<boolean> {
  if (deps.clipboard) {
    try {
      await deps.clipboard.writeText(text);
      return true;
    } catch {
      // Permission denied or not focused: try the selection path below.
    }
  }
  try {
    return deps.selectAndCopy();
  } catch {
    return false;
  }
}

/**
 * Copies the text of a read-only field. Browsers refuse the copy command on a password field, so a
 * hidden one is text for that moment; nothing is painted in between.
 */
export async function copyField(field: HTMLInputElement | null): Promise<boolean> {
  if (!field) return false;
  return copyText(field.value, {
    clipboard: navigator.clipboard,
    selectAndCopy: () => {
      const { type } = field;
      field.type = 'text';
      try {
        field.select();
        return document.execCommand('copy');
      } finally {
        field.type = type;
      }
    },
  });
}
