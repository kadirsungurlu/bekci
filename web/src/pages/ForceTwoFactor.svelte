<script lang="ts">
  // 2FA zorunluyken (ÜRÜN-54): hesapta iki adımlı doğrulama açılmadan panelin
  // geri kalanı açılmaz. Kurulum sihirbazı Hesap sekmesindekiyle aynıdır.
  import { session } from '../lib/session.svelte';
  import Icon from '../components/Icon.svelte';
  import TwoFactor from './settings/TwoFactor.svelte';
  import { t } from '../lib/i18n';
  import { APP_NAME } from '../lib/brand';

  let { onDone, onLogout }: { onDone: () => void; onLogout: () => void } = $props();

  let enabled = $derived(!!session.user?.two_factor_enabled);
</script>

<div class="wrap">
  <div class="brand"><span class="logo-dot"></span> {APP_NAME}</div>
  <div class="box">
    <div class="head">
      <div class="ic"><Icon name="lock" size={24} /></div>
      <div>
        <h1>{t('auth.force2fa.title')}<span class="dot">.</span></h1>
        <p class="muted intro">
          {t('auth.force2fa.intro', { user: session.user ? ` (${session.user.username})` : '' })}
        </p>
      </div>
    </div>
    <TwoFactor />
    <button class="btn primary big" type="button" disabled={!enabled} onclick={onDone} data-testid="force2fa-done">
      {t('auth.force2fa.continue')}
    </button>
    {#if !enabled}<p class="muted hint">{t('auth.force2fa.hint')}</p>{/if}
    <button type="button" class="linkbtn out" onclick={onLogout}>{t('common.logoutLong')}</button>
  </div>
</div>

<style>
  .wrap {
    min-height: 100vh;
    min-height: 100dvh;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 24px 16px;
    background:
      radial-gradient(900px 500px at 15% -10%, var(--auth-glow-1), transparent 60%),
      radial-gradient(800px 500px at 110% 110%, var(--auth-glow-2), transparent 60%),
      var(--bg);
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: 1.35rem;
    font-weight: 800;
    margin-bottom: 20px;
  }
  .logo-dot {
    width: 14px;
    height: 14px;
    border-radius: 50%;
    background: var(--up);
    box-shadow: 0 0 0 5px var(--up-ring);
  }
  .box {
    width: 100%;
    max-width: 560px;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .head {
    display: flex;
    gap: 14px;
    align-items: flex-start;
  }
  .head h1 {
    margin: 2px 0 6px;
    font-size: 1.4rem;
  }
  .ic {
    flex: none;
    width: 48px;
    height: 48px;
    border-radius: 12px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    background: var(--pending-soft);
    color: var(--pending);
  }
  .intro {
    margin: 0;
    font-size: 0.92rem;
  }
  .big {
    height: 44px;
  }
  .hint {
    margin: -8px 0 0;
    text-align: center;
    font-size: 0.85rem;
  }
  .out {
    align-self: center;
    font-size: 0.88rem;
    color: var(--muted);
    min-height: 44px;
  }
</style>
