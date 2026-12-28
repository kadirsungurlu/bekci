<script lang="ts">
  // Kullanıcı davet penceresi (ÜRÜN-79): e-posta + rol; sonuçta bağlantı
  // gösterilir (sistem e-postası yoksa yönetici kopyalayıp iletir).
  import { api, errorMessage, type Role, type UserInvite } from '../../lib/api';
  import { ROLE_DESCS, ROLE_LABELS } from '../../lib/session.svelte';
  import Modal from '../../components/Modal.svelte';
  import CopyButton from '../../components/CopyButton.svelte';
  import { t } from '../../lib/i18n';

  let { open = $bindable(false), oncreated }: { open: boolean; oncreated: (i: UserInvite) => void } = $props();

  const ROLES: Role[] = ['admin', 'editor', 'viewer'];
  let email = $state('');
  let displayName = $state('');
  let role = $state<Role>('viewer');
  let error = $state('');
  let busy = $state(false);
  let result = $state<{ link: string; mailed: boolean; email: string } | null>(null);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    if (!email.trim().includes('@')) return (error = t('users.invite.errEmail'));
    busy = true;
    try {
      const r = await api.createInvite(email.trim(), role, displayName.trim());
      result = { link: r.link, mailed: r.mailed, email: r.invite.email };
      oncreated(r.invite);
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  function again() {
    result = null;
    email = displayName = '';
    role = 'viewer';
  }
</script>

<Modal bind:open title={t('users.invite.title')} width={560}>
  {#if result}
    <div class="stack" data-testid="invite-result">
      <div class="alert success" role="status">
        {result.mailed ? t('users.invite.mailed', { email: result.email }) : t('users.invite.notMailed', { email: result.email })}
      </div>
      <div class="field">
        <label for="inv-link">{t('users.invite.link')}</label>
        <div class="linkrow">
          <input id="inv-link" class="input mono" readonly value={result.link} onfocus={(e) => e.currentTarget.select()} />
          <CopyButton class="btn" text={result.link} label={t('users.invite.copy')} size={15} />
        </div>
        <span class="help">{t('users.invite.linkHelp')}</span>
      </div>
    </div>
  {:else}
    <form id="invf" class="stack" onsubmit={submit} novalidate>
      <p class="text-2 nomargin">{t('users.invite.intro')}</p>
      <div class="field">
        <label for="inv-email">{t('users.invite.email')}</label>
        <!-- svelte-ignore a11y_autofocus -->
        <input id="inv-email" class="input" type="email" bind:value={email} autocomplete="off" autofocus />
      </div>
      <div class="field">
        <label for="inv-name">{t('users.invite.displayName')}</label>
        <input id="inv-name" class="input" bind:value={displayName} maxlength="100" autocomplete="off" />
      </div>
      <fieldset class="roles">
        <legend class="label">{t('users.form.role')}</legend>
        <div class="role-list">
          {#each ROLES as r (r)}
            <label class={["role", { active: role === r }]}>
              <input type="radio" name="inv-role" value={r} bind:group={role} />
              <span>
                <span class="rl">{ROLE_LABELS[r]}</span>
                <span class="rd">{ROLE_DESCS[r]}</span>
              </span>
            </label>
          {/each}
        </div>
        {#if role === 'viewer'}<span class="help">{t('users.invite.viewerHelp')}</span>{/if}
      </fieldset>
      {#if error}<div class="alert error" role="alert">{error}</div>{/if}
    </form>
  {/if}
  {#snippet footer()}
    <div class="spacer"></div>
    {#if result}
      <button type="button" class="btn" onclick={again}>{t('users.invite.another')}</button>
      <button type="button" class="btn primary" onclick={() => (open = false)}>{t('common.close')}</button>
    {:else}
      <button type="button" class="btn" onclick={() => (open = false)}>{t('common.cancel')}</button>
      <button type="submit" form="invf" class="btn primary" disabled={busy}>
        {#if busy}<span class="spinner"></span>{/if} {t('users.invite.submit')}
      </button>
    {/if}
  {/snippet}
</Modal>

<style>
  .spacer {
    flex: 1;
  }
  .linkrow {
    display: flex;
    gap: 8px;
  }
  .linkrow .input {
    flex: 1;
    min-width: 0;
  }
  .roles {
    border: none;
    margin: 0;
    padding: 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .roles legend {
    padding: 0;
    margin-bottom: 8px;
  }
  .role-list {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
  }
  .role {
    display: flex;
    gap: 10px;
    align-items: flex-start;
    padding: 12px;
    border: 1px solid var(--border-strong);
    border-radius: 10px;
    background: var(--input);
    cursor: pointer;
  }
  .role.active {
    border-color: var(--accent);
    background: var(--accent-soft);
  }
  .role input {
    margin: 3px 0 0;
    accent-color: var(--accent);
  }
  .role input:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .role.active .rd {
    color: var(--text-2);
  }
  .rl {
    display: block;
    font-weight: 700;
    font-size: 0.92rem;
  }
  .rd {
    display: block;
    font-size: 0.78rem;
    color: var(--muted);
    line-height: 1.35;
    margin-top: 2px;
  }
  @media (max-width: 640px) {
    .role-list {
      grid-template-columns: minmax(0, 1fr);
    }
    .linkrow {
      flex-direction: column;
    }
  }
</style>
