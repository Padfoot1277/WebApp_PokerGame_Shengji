<script setup lang="ts">
import { ref, computed } from "vue";
import {
  resolveGame,
  socketAddress,
  normalizeRoomCode,
  type RoomEntry,
} from "../services/room-entry";
import { recentRoom } from "../services/room-history";
const props = withDefaults(
  defineProps<{ defaultGame?: string; connecting?: boolean }>(),
  { connecting: false },
);
const emit = defineEmits<{ enter: [entry: RoomEntry]; cancel: [] }>();
const nickname = ref(localStorage.getItem("nickname") ?? "");
const room = ref(new URLSearchParams(location.search).get("room") ?? "");
const base = ref(
  import.meta.env.VITE_WS_URL ||
    `${location.protocol === "https:" ? "wss:" : "ws:"}//${location.host}/ws`,
);
const error = ref(""),
  busy = ref(false),
  saved = ref(recentRoom());
const working = computed(() => busy.value || props.connecting);
async function enter(address?: string) {
  if (working.value) return;
  error.value = "";
  if (!address && (!nickname.value.trim() || !room.value.trim())) {
    error.value = "请输入昵称和房间码";
    return;
  }
  busy.value = true;
  try {
    const old = address ? new URL(address) : null;
    const code = normalizeRoomCode(old?.searchParams.get("room") || room.value);
    const game = await resolveGame(code, address || base.value);
    const url = socketAddress(address || base.value, game);
    url.searchParams.set("room", code);
    url.searchParams.set(
      "name",
      old?.searchParams.get("name") || nickname.value.trim(),
    );
    url.searchParams.set("recover", "1");
    localStorage.setItem("nickname", url.searchParams.get("name") || "");
    emit("enter", { game, url: url.toString() });
  } catch (e) {
    error.value = e instanceof Error ? e.message : "进入房间失败";
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <section class="panel connect">
    <h2>扑克大厅</h2>
    <p class="muted">输入同一个房间码，就能和朋友坐到一桌。</p>
    <form @submit.prevent="enter()">
      <label
        >昵称<input
          v-model="nickname"
          maxlength="24"
          placeholder="让朋友认出你"
          :disabled="working"
          autocomplete="nickname" /></label
      ><label
        >房间码<input
          v-model="room"
          maxlength="32"
          placeholder="和朋友约一个房间码"
          :disabled="working"
      /></label>
      <p class="muted">房间不存在时自动创建，第一个进入的人是房主。</p>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <button class="enter" :disabled="working">
        {{ working ? "正在进入…" : "进入房间" }}</button
      ><button
        v-if="connecting"
        type="button"
        class="secondary"
        @click="$emit('cancel')"
      >
        取消连接
      </button>
    </form>
    <div v-if="saved" class="recent">
      <span>上次房间：{{ saved.code }}</span
      ><button class="secondary" :disabled="working" @click="enter(saved!.url)">
        继续进入
      </button>
    </div>
    <details>
      <summary>连接设置</summary>
      <label>服务器地址<input v-model="base" :disabled="working" /></label
      ><a href="#/archives">对局档案</a>
    </details>
  </section>
</template>
<style scoped>
.connect {
  width: 100%;
  max-width: 560px;
  margin: 24px auto;
  padding: 24px;
}
h2 {
  margin-bottom: 6px;
}
.muted {
  font-size: 13px;
  color: var(--text-muted);
}
label {
  display: flex;
  flex-direction: column;
  gap: 7px;
  margin: 18px 0;
  font-size: 14px;
}
input {
  min-width: 0;
  padding: 12px;
  border: 1px solid #cad9cf;
  border-radius: 8px;
  font: inherit;
}
.enter {
  width: 100%;
  margin-top: 16px;
}
.error {
  color: var(--color-error);
  margin-top: 12px;
}
.recent {
  margin-top: 18px;
  border-top: 1px solid #e0e8e1;
  padding-top: 16px;
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
details {
  margin-top: 18px;
  font-size: 12px;
  color: var(--text-muted);
}
summary {
  cursor: pointer;
}
a {
  color: inherit;
}
</style>
