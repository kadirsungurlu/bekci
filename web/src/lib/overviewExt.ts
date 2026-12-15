// Genel bakış (İzleyiciler) sayfasına derlemeyle eklenen şeritler (Pro: src/pro/ek/<ad>/genelbakis.svelte).
// Her biri kendi lisans/rol denetimini yapar; açık derlemede eşleşen dosya yoktur, liste boştur.
import type { Component } from 'svelte';

const mods = import.meta.glob<{ default: Component }>('../pro/ek/*/genelbakis.svelte', { eager: true });

export const overviewExtras: Component[] = Object.keys(mods)
  .sort()
  .map((k) => mods[k].default);
