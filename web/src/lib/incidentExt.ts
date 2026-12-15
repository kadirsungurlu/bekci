// Olay ayrıntısı sayfasına derlemeyle eklenen kartlar (Pro: src/pro/ek/<ad>/olay.svelte).
// Her biri `incidentId` alır, kendi lisans/rol denetimini yapar; açık derlemede eşleşen dosya
// yoktur, liste boştur.
import type { Component } from 'svelte';

const mods = import.meta.glob<{ default: Component<{ incidentId: number }> }>('../pro/ek/*/olay.svelte', { eager: true });

export const incidentExtras: Component<{ incidentId: number }>[] = Object.keys(mods)
  .sort()
  .map((k) => mods[k].default);
