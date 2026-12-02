<script lang="ts">
  // Tek boş durum bileşeni: ikon + açıklama (+ eylem). Satır içi/küçük alanlar için kompakt.
  import type { Snippet } from 'svelte';
  import Icon, { type IconName } from './Icon.svelte';

  let { icon = 'info', title = '', text = '', children }: { icon?: IconName; title?: string; text?: string; children?: Snippet } = $props();
</script>

<div class="es">
  <span class="es-ic" aria-hidden="true"><Icon name={icon} size={20} /></span>
  {#if title}<b class="es-t">{title}</b>{/if}
  {#if text}<span class="es-x">{text}</span>{/if}
  {#if children}<div class="es-a">{@render children()}</div>{/if}
</div>

<style>
  .es {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    padding: 22px 16px;
    text-align: center;
    color: var(--text-2);
    font-size: 0.9rem;
  }
  .es-ic {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    background: var(--card-2);
    border: 1px solid var(--border);
    color: var(--muted);
  }
  .es-t {
    color: var(--text);
    font-size: 0.95rem;
  }
  .es-x {
    max-width: 380px;
    line-height: 1.45;
  }
  .es-a {
    margin-top: 6px;
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
    justify-content: center;
  }
</style>
