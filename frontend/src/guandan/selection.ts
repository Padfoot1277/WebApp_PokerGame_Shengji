type Point = { pointerId: number; clientX: number; clientY: number };
type Options = {
  enabled: () => boolean;
  single: () => boolean;
  selected: () => number[];
  cards: () => number[];
  update: (ids: number[]) => void;
  hit: (point: Point) => number | null;
};

// Commit taps on release. Let vertical movement scroll the page, and roll
// back any painted selection when the browser cancels a touch gesture.
export function createSelectionGesture(options: Options) {
  let gesture:
    | (Point & {
        card: number;
        before: number[];
        add: boolean;
        painting: boolean;
        cancelled: boolean;
        seen: Set<number>;
      })
    | null = null;
  function cancel() {
    if (gesture?.painting) options.update(gesture.before);
    gesture = null;
  }
  function down(point: Point) {
    if (!options.enabled()) return false;
    const card = options.hit(point);
    if (card === null) return false;
    gesture = {
      pointerId: point.pointerId,
      clientX: point.clientX,
      clientY: point.clientY,
      card,
      before: [...options.selected()],
      add: !options.selected().includes(card),
      painting: false,
      cancelled: false,
      seen: new Set(),
    };
    return true;
  }
  function move(point: Point) {
    const g = gesture;
    if (!g || point.pointerId !== g.pointerId || g.cancelled) return;
    if (!options.enabled()) {
      cancel();
      return;
    }
    const dx = Math.abs(point.clientX - g.clientX),
      dy = Math.abs(point.clientY - g.clientY);
    if (dy > 8 && dy > dx * 1.1) {
      if (g.painting) options.update(g.before);
      g.cancelled = true;
      return;
    }
    if (options.single() || dx <= 8 || dy >= 20) return;
    const id = options.hit(point);
    if (id === null) return;
    const cards = options.cards(),
      start = cards.indexOf(g.card),
      end = cards.indexOf(id);
    if (start < 0 || end < 0) return;
    const ids = new Set(options.selected());
    for (const card of cards.slice(
      Math.min(start, end),
      Math.max(start, end) + 1,
    )) {
      if (g.seen.has(card)) continue;
      g.seen.add(card);
      if (g.add) ids.add(card);
      else ids.delete(card);
    }
    g.painting = true;
    options.update([...ids]);
  }
  function up(point: Point) {
    const g = gesture;
    if (!g || point.pointerId !== g.pointerId) return;
    move(point);
    gesture = null;
    if (
      !options.enabled() ||
      g.cancelled ||
      g.painting ||
      Math.hypot(point.clientX - g.clientX, point.clientY - g.clientY) > 8 ||
      options.hit(point) !== g.card
    )
      return;
    const ids = new Set(options.selected());
    if (ids.has(g.card)) ids.delete(g.card);
    else {
      if (options.single()) ids.clear();
      ids.add(g.card);
    }
    options.update([...ids]);
  }
  return {
    down,
    move,
    up,
    cancel,
    reset: () => {
      gesture = null;
    },
  };
}
