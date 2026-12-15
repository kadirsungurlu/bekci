<script lang="ts">
  // Küçük ve güvenli Markdown görünümü: yalnız başlık (#, ##, ###), madde
  // (- , * , 1. ) ve paragraf. HTML üretmez (innerHTML yok); metin olduğu gibi
  // düğüm içeriği olarak basılır, bu yüzden betik/bağlantı enjeksiyonu olmaz.
  let { text }: { text: string } = $props();

  type Block = { kind: 'h' | 'p' | 'ul' | 'ol'; lines: string[] };
  const blocks = $derived.by(() => {
    const out: Block[] = [];
    let cur: Block | null = null;
    for (const raw of text.split('\n')) {
      const line = raw.trimEnd();
      let m: RegExpMatchArray | null;
      if (!line.trim()) {
        cur = null;
      } else if ((m = line.match(/^#{1,3}\s+(.*)$/))) {
        out.push({ kind: 'h', lines: [m[1]] });
        cur = null;
      } else if ((m = line.match(/^\s*[-*]\s+(.*)$/))) {
        if (cur?.kind !== 'ul') out.push((cur = { kind: 'ul', lines: [] }));
        cur.lines.push(m[1]);
      } else if ((m = line.match(/^\s*\d+[.)]\s+(.*)$/))) {
        if (cur?.kind !== 'ol') out.push((cur = { kind: 'ol', lines: [] }));
        cur.lines.push(m[1]);
      } else {
        if (cur?.kind !== 'p') out.push((cur = { kind: 'p', lines: [] }));
        cur.lines.push(line);
      }
    }
    return out;
  });
</script>

<div class="md">
  {#each blocks as b, i (i)}
    {#if b.kind === 'h'}
      <h4>{b.lines[0]}</h4>
    {:else if b.kind === 'ul'}
      <ul>{#each b.lines as l, j (j)}<li>{l}</li>{/each}</ul>
    {:else if b.kind === 'ol'}
      <ol>{#each b.lines as l, j (j)}<li>{l}</li>{/each}</ol>
    {:else}
      <p>{b.lines.join('\n')}</p>
    {/if}
  {/each}
</div>

<style>
  .md {
    overflow-wrap: anywhere;
  }
  .md h4 {
    margin: 12px 0 4px;
    font-size: 0.95rem;
    font-weight: 600;
  }
  .md h4:first-child {
    margin-top: 0;
  }
  .md p {
    margin: 0 0 8px;
    white-space: pre-line;
  }
  .md ul,
  .md ol {
    margin: 0 0 8px;
    padding-left: 20px;
  }
  .md li {
    margin: 2px 0;
  }
</style>
