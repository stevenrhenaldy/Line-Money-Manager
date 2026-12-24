/**
 * One short message at the bottom of the screen, optionally with Undo. It lives outside the
 * pages, so it stays when a page saves something and then opens another page.
 */

const MESSAGE_MS = 4000;
/** Long enough to read the message and reach Undo. */
const UNDO_MS = 8000;

export interface Toast {
  message: string;
  tone: 'neutral' | 'error';
  /** Takes the action back and returns the message to show afterwards. */
  undo?: () => Promise<string>;
}

class ToastStore {
  current = $state<Toast | null>(null);
  /** Goes up after every Undo; pages read it in an effect to load their data again. */
  undoCount = $state(0);

  #timer: ReturnType<typeof setTimeout> | undefined;

  show(message: string, undo?: Toast['undo']): void {
    this.#set({ message, tone: 'neutral', undo });
  }

  showError(message: string): void {
    this.#set({ message, tone: 'error' });
  }

  dismiss(): void {
    clearTimeout(this.#timer);
    this.current = null;
  }

  /** Keeps the message while its Undo is running. */
  hold(): void {
    clearTimeout(this.#timer);
  }

  #set(toast: Toast): void {
    clearTimeout(this.#timer);
    this.current = toast;
    this.#timer = setTimeout(() => (this.current = null), toast.undo ? UNDO_MS : MESSAGE_MS);
  }
}

export const toasts = new ToastStore();
