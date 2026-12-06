/// <reference types="svelte" />
/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_LIFF_ID?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}

declare module 'bootstrap' {
  export class Modal {
    constructor(element: Element | string, options?: Record<string, unknown>);
    show(): void;
    hide(): void;
    dispose(): void;
  }
}

