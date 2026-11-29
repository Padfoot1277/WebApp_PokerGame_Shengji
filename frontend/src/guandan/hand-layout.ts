import type { Card } from "./types";

export type HandLayout = "compact" | "rank" | "suit";
export const handLayoutNames: Record<HandLayout, string> = {
  compact: "紧凑排列",
  rank: "按点数分行",
  suit: "按花色分行",
};
export function nextHandLayout(layout: HandLayout): HandLayout {
  return layout === "compact" ? "rank" : layout === "rank" ? "suit" : "compact";
}

export function handRows(cards: Card[], layout: HandLayout, level: number) {
  if (layout === "compact") return [{ key: "all", cards: [...cards] }];
  const sorted = [...cards].sort(
    (a, b) => b.rank - a.rank || a.suit.localeCompare(b.suit) || a.id - b.id,
  );
  const special = sorted.filter(
    (card) => card.rank >= 15 || card.rank === level,
  );
  const ordinary = sorted.filter(
    (card) => card.rank < 15 && card.rank !== level,
  );
  const rows = special.length ? [{ key: "special", cards: special }] : [];
  if (layout === "rank") {
    return rows.concat(
      Array.from(new Set(ordinary.map((card) => card.rank)), (rank) => ({
        key: `rank-${rank}`,
        cards: ordinary.filter((card) => card.rank === rank),
      })),
    );
  }
  return rows.concat(
    ["S", "H", "C", "D"]
      .map((suit) => ({
        key: suit,
        cards: ordinary.filter((card) => card.suit === suit),
      }))
      .filter((row) => row.cards.length),
  );
}
