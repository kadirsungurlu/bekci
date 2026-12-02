// Yatay kayan sekme şeridi: etkin sekmeyi görünüme getirir, taşan kenarlara solma maskesi koyar.
export function tabscroll(node: HTMLElement) {
  const upd = () => {
    const max = node.scrollWidth - node.clientWidth;
    node.classList.toggle('fade-l', node.scrollLeft > 4);
    node.classList.toggle('fade-r', max > 4 && node.scrollLeft < max - 4);
  };
  const center = () => {
    const a = node.querySelector<HTMLElement>('.active, [aria-selected="true"]');
    if (a && node.scrollWidth > node.clientWidth) {
      const x = a.offsetLeft - (node.clientWidth - a.offsetWidth) / 2;
      node.scrollLeft = Math.max(0, x);
    }
    upd();
  };
  node.classList.add('tabscroll');
  node.addEventListener('scroll', upd, { passive: true });
  const mo = new MutationObserver(center);
  mo.observe(node, { attributes: true, subtree: true, attributeFilter: ['class', 'aria-selected'] });
  const ro = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(upd) : null;
  ro?.observe(node);
  center();
  return {
    destroy() {
      node.removeEventListener('scroll', upd);
      mo.disconnect();
      ro?.disconnect();
    },
  };
}
