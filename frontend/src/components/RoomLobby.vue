<script setup lang="ts">
import RoomInvite from "./RoomInvite.vue";
import { lobbySeatOrder } from "../utils/table";
import { seatName } from "../utils/seat";
type Seat = {
  name: string;
  occupied: boolean;
  online: boolean;
  ready: boolean;
  isBot?: boolean;
};
const props = defineProps<{
  roomId: string;
  game: "upgrade" | "guandan";
  seats: Seat[];
  mySeat: number;
  isHost: boolean;
  hostName?: string;
  recordEnabled: boolean;
  enabled: boolean;
}>();
const emit = defineEmits<{ action: [type: string, payload?: unknown] }>();
function choose(event: Event) {
  const el = event.target as HTMLInputElement;
  emit("action", "room.configure", { game: el.value });
  el.closest(".game-options")
    ?.querySelectorAll<HTMLInputElement>('input[type="radio"]')
    .forEach((input) => {
      input.checked = input.value === props.game;
    });
}
function record(event: Event) {
  const el = event.target as HTMLInputElement;
  emit("action", "room.configure", { recordEnabled: el.checked });
  el.checked = props.recordEnabled;
}
</script>
<template>
  <section class="panel">
    <RoomInvite
      :game="game === 'guandan' ? '掼蛋' : '升级'"
      :room-id="roomId"
    />
    <div class="settings">
      <strong>{{
        isHost ? "你是房主" : `房主：${hostName || "等待房主"}`
      }}</strong>
      <div class="game-options" role="radiogroup" aria-label="玩法">
        <span aria-hidden="true">玩法</span>
        <label
          v-for="option in [
            { value: 'upgrade', label: '升级' },
            { value: 'guandan', label: '掼蛋' },
          ]"
          :key="option.value"
        >
          <input
            type="radio"
            :name="`room-game-${roomId}`"
            :value="option.value"
            :checked="game === option.value"
            :disabled="
              !isHost || !enabled || seats.some((s) => s.ready && !s.isBot)
            "
            @change="choose"
          />{{ option.label }}
        </label>
      </div>
      <label
        ><input
          type="checkbox"
          :checked="recordEnabled"
          :disabled="!isHost || !enabled"
          @change="record"
        />开启记牌器</label
      >
      <div class="buttons">
        <button
          :disabled="!isHost || !enabled || seats.every((s) => s.occupied)"
          @click="$emit('action', 'room.add_bot')"
        >
          添加机器人</button
        ><button
          class="secondary"
          :disabled="!isHost || !enabled || !seats.some((s) => s.isBot)"
          @click="$emit('action', 'room.remove_bot')"
        >
          移除机器人
        </button>
      </div>
      <small>房主可在开局前调整设置。</small>
    </div>
    <h3>选择座位</h3>
    <p class="hint">
      已入座 {{ seats.filter((s) => s.occupied).length }}/4 · 已准备
      {{ seats.filter((s) => s.ready).length }}/4 · 对家同队
    </p>
    <div class="seats">
      <article
        v-for="index in lobbySeatOrder"
        :key="index"
        :class="{ mine: index === mySeat }"
      >
        <strong
          >{{ seatName(index) }} {{ index === mySeat ? "· 我" : "" }}</strong
        >
        <p>{{ seats[index]?.name || "等待朋友入座" }}</p>
        <small>{{
          !seats[index]?.occupied
            ? "空位"
            : !seats[index]?.online
              ? "离线"
              : seats[index]?.ready
                ? "已准备"
                : "未准备"
        }}</small>
        <div class="buttons">
          <button
            v-if="!seats[index]?.occupied"
            :disabled="!enabled"
            @click="$emit('action', 'room.sit', { seat: index })"
          >
            入座</button
          ><template v-if="index === mySeat"
            ><button
              :disabled="!enabled"
              @click="
                $emit(
                  'action',
                  seats[index]?.ready ? 'room.unready' : 'room.ready',
                )
              "
            >
              {{ seats[index]?.ready ? "取消准备" : "准备" }}</button
            ><button
              class="secondary"
              :disabled="!enabled"
              @click="$emit('action', 'room.leave_seat')"
            >
              离座
            </button></template
          >
        </div>
      </article>
    </div>
  </section>
</template>
<style scoped>
.settings {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  padding-bottom: 16px;
  margin-bottom: 16px;
  border-bottom: 1px solid #e0e8e1;
  font-size: 13px;
}
.settings label {
  display: flex;
  gap: 6px;
  align-items: center;
}
.game-options {
  display: flex;
  align-items: center;
  gap: 12px;
  white-space: nowrap;
}
.game-options input {
  margin: 0;
}
.settings small {
  width: 100%;
}
.buttons {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 8px;
}
.settings .buttons {
  margin: 0;
}
small,
.hint {
  font-size: 13px;
  color: var(--text-muted);
}
.hint {
  margin-bottom: 12px;
}
.seats {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
article {
  padding: 14px;
  background: #f2f7f4;
  border-radius: 12px;
  min-width: 0;
  overflow-wrap: anywhere;
}
.mine {
  outline: 2px solid #20856d;
}
</style>
