import { ref } from "vue";
import type { Message } from "./types";
import { rememberRoom } from "../services/room-history";

export function identityKey(address: string) {
  const url = new URL(address);
  return `guandan-identity:${url.origin}${url.pathname}:${url.searchParams.get("room") || "default"}:${(url.searchParams.get("name") || "").trim()}`;
}

// Separate identity and socket keep the two game protocols isolated.
export function createConnection(receive: (message: Message) => void) {
  const status = ref<"idle" | "connecting" | "open" | "closed">("idle");
  const pending = ref(false);
  let socket: WebSocket | null = null;
  let generation = 0;
  let retry = 0;
  let address = "";
  let timer: ReturnType<typeof setTimeout> | undefined;
  let ackTimer: ReturnType<typeof setTimeout> | undefined;
  let request: { type: string; payload: unknown; reqId: string } | null = null;
  function close() {
    generation++;
    clearTimeout(timer);
    clearTimeout(ackTimer);
    socket?.close();
    socket = null;
    request = null;
    pending.value = false;
    status.value = "idle";
  }
  function armAck() {
    clearTimeout(ackTimer);
    ackTimer = setTimeout(() => socket?.close(), 8000);
  }
  function open(epoch: number) {
    if (epoch !== generation) return;
    status.value = "connecting";
    const url = new URL(address);
    const key = identityKey(address);
    const token = sessionStorage.getItem(key) || localStorage.getItem(key);
    if (token) url.searchParams.set("token", token);
    const ws = new WebSocket(url);
    socket = ws;
    ws.onmessage = (event) => {
      if (epoch !== generation || socket !== ws) return;
      let message: Message;
      try {
        message = JSON.parse(event.data);
      } catch {
        return;
      }
      if (message.type === "hello") {
        rememberRoom("guandan", address);
        sessionStorage.setItem("guandan-token", message.token);
        sessionStorage.setItem(key, message.token);
        localStorage.setItem(key, message.token);
        localStorage.setItem("guandan-last-url", address);
        status.value = "open";
        retry = 0;
        if (request) {
          ws.send(JSON.stringify(request));
          armAck();
        }
      }
      if (message.type === "ack" && request?.reqId === message.reqId) {
        request = null;
        pending.value = false;
        clearTimeout(ackTimer);
      }
      receive(message);
    };
    ws.onerror = () => ws.close();
    ws.onclose = (event) => {
      if (epoch !== generation || socket !== ws) return;
      clearTimeout(ackTimer);
      if (event.code === 4001 || event.code === 4003) {
        if (event.code === 4003) {
          sessionStorage.removeItem("guandan-token");
          sessionStorage.removeItem(key);
          localStorage.removeItem(key);
        }
        sessionStorage.removeItem("guandan-url");
        close();
        receive({
          type: "error",
          message:
            event.code === 4001
              ? "此身份已在其他页面连接，请在原页面继续或更换身份。"
              : "身份已过期，请重新加入房间。",
        });
        return;
      }
      status.value = "closed";
      timer = setTimeout(
        () => open(epoch),
        Math.min(8000, 500 * 2 ** Math.min(retry++, 4)),
      );
    };
  }
  function connect(url: string) {
    close();
    // Migrate an existing open tab without assigning its old identity to a
    // different server, room or nickname.
    const previous = sessionStorage.getItem("guandan-url");
    const legacy = sessionStorage.getItem("guandan-token");
    try {
      if (
        previous &&
        legacy &&
        identityKey(previous) === identityKey(url) &&
        !sessionStorage.getItem(identityKey(url))
      )
        sessionStorage.setItem(identityKey(url), legacy);
    } catch {
      /* Ignore an obsolete address. */
    }
    const clean = new URL(url);
    clean.searchParams.delete("token");
    url = clean.toString();
    address = url;
    retry = 0;
    sessionStorage.setItem("guandan-url", url);
    open(generation);
  }
  function forget(url = address) {
    const last = localStorage.getItem("guandan-last-url");
    if (url) {
      const key = identityKey(url);
      sessionStorage.removeItem(key);
      localStorage.removeItem(key);
      if (last && identityKey(last) === key)
        localStorage.removeItem("guandan-last-url");
    }
    sessionStorage.removeItem("guandan-token");
  }
  function send(type: string, payload: unknown = {}) {
    if (
      pending.value ||
      status.value !== "open" ||
      socket?.readyState !== WebSocket.OPEN
    )
      return false;
    request = {
      type,
      payload,
      reqId: Array.from(crypto.getRandomValues(new Uint32Array(4)), (n) =>
        n.toString(16),
      ).join("-"),
    };
    pending.value = true;
    socket.send(JSON.stringify(request));
    armAck();
    return true;
  }
  return { status, pending, connect, send, close, forget };
}
