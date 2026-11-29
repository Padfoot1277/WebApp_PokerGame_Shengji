export interface Card {
  id: number;
  suit: string;
  rank: number;
}
export interface Pattern {
  kind: string;
  rank: number;
  size: number;
  key: string;
  label: string;
}
export interface Move {
  cards: Card[];
  pattern?: Pattern;
  pass: boolean;
}
export interface Seat {
  isBot?: boolean;
  name: string;
  occupied: boolean;
  online: boolean;
  ready: boolean;
  count: number;
  place: number;
}
export interface Tribute {
  submitted?: boolean;
  from: number;
  to: number;
  card: Card;
  returned?: Card;
}
export interface View {
  exchangeLog?: string[];
  exchangeReason?: string;
  recordEnabled: boolean;
  record: number[] | null;
  isHost?: boolean;
  hostName?: string;
  action: {
    id: string;
    kind: "replace" | "reset";
    seat: number;
    name: string;
    votes: boolean[];
    eligible: boolean[];
    mine: boolean;
    expires: number;
  } | null;
  roomId: string;
  mySeat: number;
  phase: "lobby" | "tribute" | "return" | "play" | "settle" | "over";
  seats: Seat[];
  hand: Card[];
  levels: number[];
  level: number;
  playingTeam: number;
  round: number;
  turn: number;
  lastSeat: number;
  last: Move | null;
  moves: (Move | null)[];
  previous: (Move | null)[];
  finish: number[] | null;
  tributes: Tribute[];
  returned: boolean[];
  result: string;
  notice: string;
  version: number;
}
export type Message =
  | { type: "room.redirect"; game: "upgrade" | "guandan"; token: string }
  | { type: "hello"; uid: string; token: string; name: string }
  | { type: "snapshot"; state: View }
  | {
      type: "ack";
      reqId: string;
      ok: boolean;
      message: string;
      version: number;
    }
  | { type: "analysis"; cardIds: number[]; patterns: Pattern[] | null }
  | { type: "error" | "notice"; message: string };
export function rankName(rank: number): string {
  return (
    (
      { 11: "J", 12: "Q", 13: "K", 14: "A", 15: "小王", 16: "大王" } as Record<
        number,
        string
      >
    )[rank] ?? String(rank)
  );
}
