export interface RecentRoom {
  game: "upgrade" | "guandan";
  url: string;
  code: string;
  name: string;
}

export function rememberRoom(game: RecentRoom["game"], address: string) {
  const url = new URL(address);
  url.searchParams.delete("token");
  localStorage.setItem(
    "poker-last-room",
    JSON.stringify({ game, url: url.toString() }),
  );
}
export function recentRoom(): RecentRoom | null {
  try {
    const raw = localStorage.getItem("poker-last-room");
    const saved = raw
      ? JSON.parse(raw)
      : { game: "guandan", url: localStorage.getItem("guandan-last-url") };
    if (!["upgrade", "guandan"].includes(saved.game) || !saved.url) return null;
    const url = new URL(saved.url),
      code = url.searchParams.get("room");
    if (!["ws:", "wss:"].includes(url.protocol) || !code) return null;
    url.searchParams.delete("token");
    return {
      game: saved.game,
      url: url.toString(),
      code,
      name: url.searchParams.get("name") || "",
    };
  } catch {
    return null;
  }
}
