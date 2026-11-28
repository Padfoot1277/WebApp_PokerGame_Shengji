<script setup lang="ts">
import { ref } from "vue";
import { invitationUrl } from "../services/room-entry";
defineProps<{ game: string; roomId: string }>();
const message = ref("");
const manual = ref("");
const manualInput = ref<HTMLInputElement | null>(null);
const pageUrl = location.href;
async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text);
    manual.value = "";
    message.value = "已复制，发给朋友即可";
  } catch {
    manual.value = text;
    message.value = "长按或选中下面的内容复制";
  }
}
</script>
<template>
  <div class="room-invite">
    <div>
      <p class="room-kind">{{ game }}房间</p>
      <h2>{{ roomId }}</h2>
      <p class="hint">把房间码或邀请链接发给朋友，一起入座准备。</p>
    </div>
    <div class="invite-actions">
      <button @click="copy(roomId)">复制房间码</button
      ><button class="secondary" @click="copy(invitationUrl(pageUrl, roomId))">
        复制邀请链接
      </button>
    </div>
    <p v-if="message" class="copy-status" role="status">{{ message }}</p>
    <input
      v-if="manual"
      ref="manualInput"
      class="manual-copy"
      :value="manual"
      aria-label="手动复制邀请内容"
      readonly
      @focus="manualInput?.select()"
      @click="manualInput?.select()"
    />
  </div>
</template>
<style scoped>
.room-invite {
  padding-bottom: 18px;
  margin-bottom: 18px;
  border-bottom: 1px solid #e0e8e1;
}
.room-kind,
.hint {
  font-size: 13px;
  color: var(--text-muted);
}
h2 {
  font-size: 26px;
  color: #235e4b;
  letter-spacing: 2px;
  margin: 4px 0 6px;
  overflow-wrap: anywhere;
}
.invite-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 12px;
}
.invite-actions button {
  font-size: 13px;
}
.copy-status {
  font-size: 13px;
  color: #26765c;
  margin-top: 8px;
}
.manual-copy {
  width: 100%;
  padding: 10px;
  border: 1px solid #cad9cf;
  border-radius: 8px;
  margin-top: 8px;
  font: inherit;
}
</style>
