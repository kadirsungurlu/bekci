// Derlemeye eklenen kanal türlerini (Pro: src/pro/ek/<ad>/kanal.svelte.ts) yükler; her biri
// notifyTypes.registerNotifyType ile kendini kaydeder. Açık derlemede eşleşen dosya yoktur.
import.meta.glob('../pro/ek/*/kanal.svelte.ts', { eager: true });
