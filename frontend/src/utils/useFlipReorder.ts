import { useLayoutEffect, useRef } from 'react';

/**
 * FLIP animation for reordering card grids. Attach the returned ref to a
 * container and give each card a `data-flip-id`. When the order of the cards
 * changes, each card that moved is animated from its previous position to the
 * new one with the Web Animations API — so during drag-to-reorder the cards
 * slide smoothly into place.
 *
 * Positions are measured relative to the container, and nothing animates
 * unless the card order really changed. Before, positions were taken relative
 * to the window: after scrolling, the next background refresh (every few
 * seconds) made every card jump by the scrolled distance and slide back, which
 * looked like the page collapsing and reloading.
 *
 * `active` gates the effect to the sortable view.
 */
export function useFlipReorder<T extends HTMLElement>(active: boolean) {
    const containerRef = useRef<T | null>(null);
    const prev = useRef<Map<string, { left: number; top: number }>>(new Map());
    const prevOrder = useRef('');

    useLayoutEffect(() => {
        const container = containerRef.current;
        if (!container) return;

        const box = container.getBoundingClientRect();
        const els = Array.from(container.querySelectorAll<HTMLElement>('[data-flip-id]'));
        const order = els.map(el => el.dataset.flipId).join(',');
        const reordered = order !== prevOrder.current;
        const next = new Map<string, { left: number; top: number }>();

        els.forEach(el => {
            const id = el.dataset.flipId!;
            const rect = el.getBoundingClientRect();
            const pos = { left: rect.left - box.left, top: rect.top - box.top };
            next.set(id, pos);

            if (!active || !reordered) return;
            const before = prev.current.get(id);
            if (!before) return;

            const dx = before.left - pos.left;
            const dy = before.top - pos.top;
            if (dx === 0 && dy === 0) return;

            el.animate(
                [
                    { transform: `translate(${dx}px, ${dy}px)` },
                    { transform: 'translate(0, 0)' }
                ],
                { duration: 180, easing: 'ease-out' }
            );
        });

        prev.current = next;
        prevOrder.current = order;
    });

    return containerRef;
}
