import { onMounted, onUnmounted, ref, watch, type Ref } from "vue";
import type { View } from "./types";

export function turnSignal(view: View | null): string {
  if (!view || view.mySeat < 0) return "";
  const action =
    (view.phase === "play" && view.turn === view.mySeat) ||
    (view.phase === "tribute" &&
      view.tributes.some((t) => t.from === view.mySeat && !t.submitted)) ||
    (view.phase === "return" &&
      view.tributes.some((t, i) => t.to === view.mySeat && !view.returned[i]));
  return action
    ? `${view.roomId}:${view.round}:${view.phase}:${view.mySeat}`
    : "";
}

export function useTurnReminder(view: Ref<View | null>, status: Ref<string>) {
  const sound = ref(
    localStorage.getItem("guandan-sound") ??
      localStorage.getItem("shengji-sound") ??
      "true",
  );
  const vibration = ref(
    localStorage.getItem("guandan-vibration") ??
      localStorage.getItem("shengji-vibration") ??
      "true",
  );
  let audio: AudioContext | null = null;
  function unlock() {
    if (sound.value !== "true") return;
    try {
      audio ??= new AudioContext();
      void audio.resume().catch(() => {});
    } catch {
      /* Audio is optional. */
    }
  }
  watch(sound, (value) => {
    localStorage.setItem("guandan-sound", value);
    if (value === "true") unlock();
  });
  watch(vibration, (value) => localStorage.setItem("guandan-vibration", value));
  watch(
    () => (status.value === "open" ? turnSignal(view.value) : ""),
    (key) => {
      if (!key) return;
      try {
        if (vibration.value === "true") navigator.vibrate?.(80);
      } catch {
        /* Optional device support. */
      }
      if (sound.value === "true" && audio?.state === "running") {
        const tone = audio.createOscillator(),
          gain = audio.createGain();
        tone.connect(gain);
        gain.connect(audio.destination);
        tone.frequency.value = 660;
        gain.gain.value = 0.04;
        tone.onended = () => {
          tone.disconnect();
          gain.disconnect();
        };
        tone.start();
        tone.stop(audio.currentTime + 0.12);
      }
    },
  );
  onMounted(() => {
    window.addEventListener("pointerdown", unlock);
    window.addEventListener("keydown", unlock);
  });
  onUnmounted(() => {
    window.removeEventListener("pointerdown", unlock);
    window.removeEventListener("keydown", unlock);
    void audio?.close().catch(() => {});
  });
  return { sound, vibration };
}
