import type { Card, Move, View } from "./types";

export function completedReturnNotice(before: View | null, next: View): string {
  if (
    !before ||
    before.roomId !== next.roomId ||
    before.round !== next.round ||
    before.phase !== "return" ||
    next.phase !== "play"
  )
    return "";
  const events = next.exchangeLog ?? [];
  return events[events.length - 1] || next.notice;
}

export function passedOwnTurn(before: View | null, next: View): boolean {
  return (
    !!before &&
    before.roomId === next.roomId &&
    before.round === next.round &&
    next.mySeat >= 0 &&
    before.turn === next.mySeat &&
    next.turn !== next.mySeat &&
    next.moves[next.mySeat]?.pass === true
  );
}

// Sort physical cards without changing their rank or wildcard declaration.
export function orderedPlayedCards(move: Move): Card[] {
  const pattern = move.pattern;
  const runLength =
    pattern?.kind === "pairs" ? 3 : pattern?.kind === "triples" ? 2 : 5;
  const isRun = ["straight", "flush", "pairs", "triples"].includes(
    pattern?.kind ?? "",
  );
  const lowAce = isRun && pattern?.rank === runLength;
  const rank = (card: Card) => (lowAce && card.rank === 14 ? 1 : card.rank);
  return [...move.cards].sort((a, b) => {
    if (pattern?.kind === "full") {
      const main =
        Number(b.rank === pattern.rank) - Number(a.rank === pattern.rank);
      if (main) return main;
    }
    return rank(a) - rank(b) || a.suit.localeCompare(b.suit) || a.id - b.id;
  });
}

export function tableMoves(
  view: View | null,
  history: boolean,
): (Move | null)[] {
  if (!view) return [];
  const moves = history ? view.previous : view.moves;
  return moves.map((move, seat) => {
    if (!history && view.phase === "play" && seat === view.turn) return null;
    return move ? { ...move, cards: orderedPlayedCards(move) } : null;
  });
}
