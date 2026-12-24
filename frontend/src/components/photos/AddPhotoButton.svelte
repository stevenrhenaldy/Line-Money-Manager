<!-- Picks a photo and makes it ready to send. -->
<script lang="ts">
  import { t } from '../../lib/i18n';
  import { shrinkPhoto } from '../../lib/photos';

  interface Props {
    lang: string;
    disabled?: boolean;
    /** True while a picked photo is made ready. */
    working?: boolean;
    onPicked: (photo: File) => void;
    onError: (message: string) => void;
  }

  let { lang, disabled = false, working = $bindable(false), onPicked, onError }: Props = $props();

  let input = $state<HTMLInputElement>();

  async function pick(event: Event & { currentTarget: HTMLInputElement }): Promise<void> {
    const file = event.currentTarget.files?.[0];
    event.currentTarget.value = '';
    if (!file) {
      return;
    }
    working = true;
    const photo = await shrinkPhoto(file);
    working = false;
    if (photo === null) {
      onError(t(lang, 'photos.unreadable'));
    } else {
      onPicked(photo);
    }
  }
</script>

<input bind:this={input} type="file" accept="image/*" class="hidden" onchange={pick} />
<button
  type="button"
  class="btn btn-outline btn-primary btn-sm"
  disabled={disabled || working}
  onclick={() => input?.click()}
>
  {#if disabled || working}
    <span class="loading loading-spinner loading-xs" role="status" aria-hidden="true"></span>
  {/if}
  {t(lang, 'photos.add')}
</button>
