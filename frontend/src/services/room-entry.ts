import { useGameStore } from "../store/game";

export type GameType = "upgrade" | "guandan";
export interface RoomEntry {
  game: GameType;
  url: string;
}

export function roomCode(game: GameType) {
  const random = Array.from(crypto.getRandomValues(new Uint8Array(5)), (n) =>
    (n % 36).toString(36),
  )
    .join("")
    .toUpperCase();
  return `${game === "guandan" ? "G" : "S"}-${random}`;
}

export function socketAddress(base: string, game: GameType) {
  const url = new URL(base);
  if (!["ws:", "wss:"].includes(url.protocol))
    throw Error("服务器地址格式有误");
  url.pathname = url.pathname.replace(/\/guandan\/?$/, "").replace(/\/$/, "");
  if (game === "guandan") url.pathname += "/guandan";
  url.searchParams.delete("token");
  return url;
}

export async function resolveGame(
  code: string,
  base: string,
): Promise<GameType> {
  // Existing rooms keep their mode; a missing code creates a default lobby.
  const url = socketAddress(base, "upgrade");
  url.protocol = url.protocol === "wss:" ? "https:" : "http:";
  url.pathname = url.pathname.replace(/\/ws$/, "") + "/api/rooms/type";
  url.search = "";
  url.searchParams.set("room", code);
  const response = await fetch(url, { signal: AbortSignal.timeout(5000) });
  if (!response.ok) throw Error("无法识别房间，请检查房间码和服务器地址");
  const result = await response.json();
  if (!result.exists) return "upgrade";
  if (result.game !== "upgrade" && result.game !== "guandan")
    throw Error("房间类型无效");
  return result.game;
}

export function normalizeRoomCode(code: string) {
  const trimmed = code.trim();
  return /^[GS]-[A-Z0-9]{5}$/i.test(trimmed) ? trimmed.toUpperCase() : trimmed;
}

export function invitationUrl(base: string, code: string) {
  const url = new URL(base);
  url.search = "";
  url.hash = "/";
  url.searchParams.set("room", code);
  return url.toString();
}

export function clearInvitation() {
  const page = new URL(location.href);
  if (page.searchParams.has("room")) {
    page.searchParams.delete("room");
    history.replaceState(history.state, "", page.toString());
  }
}

export function redirectedRoom(
  game: GameType,
  token: string,
  address: string,
): RoomEntry {
  const url = socketAddress(address, game);
  if (game === "guandan") {
    const key = `guandan-identity:${url.origin}${url.pathname}:${url.searchParams.get("room") || "default"}:${(url.searchParams.get("name") || "").trim()}`;
    sessionStorage.setItem(key, token);
    sessionStorage.setItem("guandan-token", token);
  } else sessionStorage.setItem("shengji-token", token);
  return { game, url: url.toString() };
}

export function enterRoom(entry: RoomEntry) {
  clearInvitation();
  if (entry.game === "guandan") {
    sessionStorage.setItem("guandan-url", entry.url);
    location.hash = "/guandan";
  } else {
    sessionStorage.removeItem("guandan-url");
    location.hash = "/";
    useGameStore().connect(entry.url);
  }
}
