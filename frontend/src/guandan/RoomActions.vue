<script setup lang="ts">
import { ref, watch } from "vue";
import type { View } from "./types";
import { seatName } from "../utils/seat";
const props = defineProps<{
  view: View;
  usable: boolean;
  showManagement?: boolean;
}>();
defineEmits<{ send: [type: string, payload?: unknown] }>();
const confirmReset = ref(false);
watch(
  () => props.view.action,
  () => {
    confirmReset.value = false;
  },
);
</script>
<template>
  <section v-if="view.action" class="panel proposal" aria-live="polite">
    <h3>
      {{ view.action.kind === "replace" ? "离线座位替补申请" : "结束本场申请" }}
    </h3>
    <p v-if="view.action.kind === 'replace'">
      {{ view.action.name }} 申请接替
      {{ seatName(view.action.seat) }}，接替后将获得该座位手牌并继续当前牌局。
    </p>
    <p v-else>
      所有在线牌手同意后，当前牌局和双方级数将清除，返回打2的准备大厅。在线玩家保留座位，离线座位释放。
    </p>
    <ul>
      <template v-for="(eligible, index) in view.action.eligible" :key="index"
        ><li v-if="eligible">
          {{ view.seats[index]?.name }}：{{
            view.action.votes[index] ? "已同意" : "等待确认"
          }}
        </li></template
      >
    </ul>
    <div class="actions">
      <button
        v-if="view.mySeat >= 0 && view.action.eligible[view.mySeat]"
        :disabled="!usable || view.action.votes[view.mySeat]"
        @click="$emit('send', 'room.approve', { actionId: view.action.id })"
      >
        {{
          view.action.votes[view.mySeat]
            ? "已同意"
            : view.action.kind === "replace"
              ? "同意替补"
              : "同意结束本场"
        }}
      </button>
      <button
        v-if="view.mySeat >= 0 || view.action.mine"
        class="secondary"
        :disabled="!usable"
        @click="$emit('send', 'room.cancel', { actionId: view.action.id })"
      >
        取消申请
      </button>
    </div>
    <p class="muted">
      申请5分钟内有效。原牌手重连、在线牌手或申请者离线时，申请自动取消。
    </p>
  </section>
  <section v-if="showManagement" class="panel room-management">
    <p class="muted">
      原玩家可用原房间码和原昵称恢复本机座位。需要换人时，由替补者加入房间观战，再申请接替离线座位，原在线牌手全部同意后生效。
    </p>
    <div v-for="(seat, index) in view.seats" :key="index" class="seat-action">
      <template v-if="seat.occupied && !seat.online"
        ><span>{{ seatName(index) }} · {{ seat.name }} · 离线</span
        ><button
          v-if="view.mySeat < 0"
          class="secondary"
          :disabled="!usable || !!view.action"
          @click="$emit('send', 'room.request_replace', { seat: index })"
        >
          申请接替
        </button></template
      >
      <template
        v-else-if="
          !seat.occupied &&
          view.mySeat < 0 &&
          ['settle', 'over'].includes(view.phase)
        "
        ><span>{{ seatName(index) }} · 空位</span
        ><button
          class="secondary"
          :disabled="!usable || !!view.action"
          @click="$emit('send', 'room.sit', { seat: index })"
        >
          坐这里
        </button></template
      >
    </div>
    <div v-if="view.mySeat >= 0" class="actions">
      <button
        v-if="['settle', 'over'].includes(view.phase)"
        class="secondary"
        :disabled="!usable || !!view.action"
        @click="$emit('send', 'room.leave')"
      >
        离开座位
      </button>
      <button
        v-if="view.phase !== 'lobby' && !confirmReset"
        class="secondary"
        :disabled="!usable || !!view.action"
        @click="confirmReset = true"
      >
        申请结束本场
      </button>
    </div>
    <div v-if="confirmReset" class="reset-confirm">
      <p>
        结束本场将清除当前牌局和级数。需所有在线牌手同意；只有你在线时，确认发起即生效。
      </p>
      <div class="actions">
        <button
          :disabled="!usable || !!view.action"
          @click="
            confirmReset = false;
            $emit('send', 'room.request_reset');
          "
        >
          确认发起</button
        ><button class="secondary" @click="confirmReset = false">取消</button>
      </div>
    </div>
  </section>
</template>
<style scoped>
summary {
  cursor: pointer;
}
.actions,
.seat-action {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 10px;
}
.seat-action:empty {
  display: none;
}
.muted {
  font-size: 13px;
  color: var(--text-muted);
  margin-top: 10px;
}
.proposal {
  background: #fff8dc;
  border-color: #cdb57a;
}
ul {
  padding-left: 24px;
  margin-top: 10px;
}
.reset-confirm {
  margin-top: 12px;
  padding: 12px;
  border: 1px solid #dccdaa;
  border-radius: 8px;
}
</style>
