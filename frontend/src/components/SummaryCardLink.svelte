<script lang="ts">
  interface Props {
    href: string;
    label: string;
    /** Makes the whole card open the link, for a card that is only about it. */
    wholeCard?: boolean;
  }

  let { href, label, wholeCard = false }: Props = $props();
</script>

<!--
  The whole-card link looks like the button but is not one: a daisyUI button moves while it is
  pressed, which would shrink the area stretched over the card and cancel the tap.
-->
<a {href} class={wholeCard ? 'text-sm font-semibold after:absolute after:inset-0' : 'btn btn-xs btn-ghost -me-2 text-sm'}>
  {label}
</a>
