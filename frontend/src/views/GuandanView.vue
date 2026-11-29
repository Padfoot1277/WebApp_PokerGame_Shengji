<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import GuandanCard from "../guandan/GuandanCard.vue";
import { createConnection } from "../guandan/connection";
import { createSelectionGesture } from "../guandan/selection";
import { useTurnReminder } from "../guandan/reminder";
import RoomActions from "../guandan/RoomActions.vue";
import ConnectionPanel from "../components/ConnectionPanel.vue";
import RoomLobby from "../components/RoomLobby.vue";
import Record from "../components/Record.vue";
import GameRules from "../components/GameRules.vue";
import {
  redirectedRoom,
  enterRoom,
  clearInvitation,
  type RoomEntry,
} from "../services/room-entry";
import { seatOffsets } from "../utils/table";
import {
  rankName,
  type Message,
  type Pattern,
  type View,
} from "../guandan/types";
import { relativeSeat } from "../utils/seat";

const view = ref<View | null>(null);
const error = ref("");
const selected = ref<number[]>([]);
const patterns = ref<Pattern[]>([]);
const declaration = ref("");
const history = ref(false);
const logs = ref<string[]>([]);
const optionsOpen = ref(false);
const connection = createConnection(receive);
const { status, pending } = connection;
const { sound, vibration } = useTurnReminder(view, status);
const usable = computed(() => status.value === "open" && !pending.value);
const between = computed(
  () => !!view.value && ["lobby", "settle", "over"].includes(view.value.phase),
);
const allReady = computed(() =>
  view.value?.seats.every((s) => s.occupied && s.online && s.ready),
);
const mySeat = computed(() => view.value?.mySeat ?? -1);
const order = computed(() =>
  seatOffsets.map((offset) => (Math.max(0, mySeat.value) + offset) % 4),
);
const myTurn = computed(
  () =>
    view.value?.phase === "play" &&
    view.value.turn === mySeat.value &&
    mySeat.value >= 0,
);
const mustReturn = computed(
  () =>
    view.value?.phase === "return" &&
    view.value.tributes.some(
      (t, i) => t.to === mySeat.value && !view.value?.returned[i],
    ),
);
const canSelect = computed(
  () =>
    mySeat.value >= 0 &&
    status.value === "open" &&
    !history.value &&
    (view.value?.phase === "play" || mustReturn.value),
);
const displayedMoves = computed(() =>
  history.value ? view.value?.previous : view.value?.moves,
);
const guide = computed(() => {
  const v = view.value;
  if (!v) return "";
  if (v.phase === "lobby") return "对家同队，四人入座并准备后即可开始。";
  if (v.phase === "return")
    return mustReturn.value
      ? "请选一张点数不超过10的牌还贡；没有时还最小点数牌。"
      : "等待收贡玩家还牌，完成后开始出牌。";
  if (v.phase === "settle" || v.phase === "over")
    return "四人准备后，开始下一局或重新开赛。";
  if (myTurn.value)
    return v.last
      ? "轮到你：压过当前牌，或选择“过”。"
      : "轮到你领出，可以出任意合法牌型。";
  return `等待${player(v.turn)}出牌。可以先选择手牌。`;
});
function player(seat: number) {
  const name = view.value?.seats[seat]?.name;
  return `${relativeSeat(seat, mySeat.value)}${name ? ` · ${name}` : ""}`;
}
function lobbyAction(type: string, payload: unknown = {}) {
  const mapped: Record<string, string> = {
    "room.ready": "game.ready",
    "room.unready": "game.ready",
    "room.leave_seat": "room.leave",
  };
  send(mapped[type] || type, payload);
}
function receive(message: Message) {
  if (message.type === "room.redirect") {
    const address = sessionStorage.getItem("guandan-url");
    if (address) {
      const entry = redirectedRoom(message.game, message.token, address);
      if (entry.game === "guandan") connection.connect(entry.url);
      else {
        leave();
        enterRoom(entry);
      }
    }
    return;
  }

  if (message.type === "snapshot") {
    const old = view.value;
    view.value = message.state;
    if (
      !old ||
      old.round !== message.state.round ||
      old.phase !== message.state.phase
    ) {
      selected.value = [];
      history.value = false;
    } else
      selected.value = selected.value.filter((id) =>
        message.state.hand.some((c) => c.id === id),
      );
    if (message.state.notice && message.state.notice !== old?.notice)
      logs.value = [...logs.value, message.state.notice].slice(-50);
  } else if (message.type === "analysis") {
    if (
      [...message.cardIds].sort((a, b) => a - b).join() ===
      [...selected.value].sort((a, b) => a - b).join()
    ) {
      patterns.value = message.patterns ?? [];
      if (!patterns.value.length) error.value = "所选手牌不能组成合法牌型。";
    }
  } else if (message.type === "ack") {
    if (!message.ok) error.value = message.message;
  } else if (message.type === "error" || message.type === "notice")
    error.value = message.message;
}
function send(type: string, payload: unknown = {}) {
  error.value = "";
  if (!connection.send(type, payload))
    error.value = "连接尚未恢复，或上一操作正在确认中。";
}
function join(entry: RoomEntry) {
  if (entry.game === "guandan") {
    error.value = "";
    view.value = null;
    connection.connect(entry.url);
  } else {
    leave();
    enterRoom(entry);
  }
}
function leave() {
  clearInvitation();
  connection.close();
  sessionStorage.removeItem("guandan-url");
  view.value = null;
  selected.value = [];
  logs.value = [];
  optionsOpen.value = false;
  location.hash = "/";
}
function toggle(id: number) {
  if (!canSelect.value || pending.value) return;
  selected.value = selected.value.includes(id)
    ? selected.value.filter((n) => n !== id)
    : mustReturn.value
      ? [id]
      : [...selected.value, id];
}
const gesture = createSelectionGesture({
  enabled: () => canSelect.value && !pending.value && status.value === "open",
  single: () => mustReturn.value,
  selected: () => selected.value,
  cards: () => view.value?.hand.map((c) => c.id) ?? [],
  update: (ids) => {
    selected.value = ids.filter((id) =>
      view.value?.hand.some((c) => c.id === id),
    );
  },
  hit: (point) => {
    const element = document
      .elementFromPoint(point.clientX, point.clientY)
      ?.closest<HTMLElement>(".hand-cards [data-card-id]");
    return element ? Number(element.dataset.cardId) : null;
  },
});
function pointerDown(event: PointerEvent) {
  if (event.isPrimary && event.button === 0 && gesture.down(event))
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
}
watch(
  () =>
    `${view.value?.roomId}:${view.value?.round}:${view.value?.phase}:${view.value?.mySeat}:${view.value?.hand.map((c) => c.id).join(",")}`,
  () => gesture.reset(),
);
watch(pending, (value) => {
  if (value) gesture.reset();
});
watch(
  () => selected.value.join(","),
  () => {
    patterns.value = [];
    declaration.value = "";
  },
);
watch(history, () => {
  gesture.reset();
  selected.value = [];
});
watch(
  () => view.value?.phase,
  (phase, oldPhase) => {
    if (phase && phase !== oldPhase) {
      optionsOpen.value = false;
      window.scrollTo({ top: 0 });
    }
  },
);
onMounted(() => {
  const saved = sessionStorage.getItem("guandan-url");
  if (saved) {
    try {
      const url = new URL(saved);
      if (["ws:", "wss:"].includes(url.protocol)) connection.connect(saved);
    } catch {
      sessionStorage.removeItem("guandan-url");
    }
  }
});
onUnmounted(() => connection.close());
</script>

<template>
  <div class="view-container gd-view">
    <div v-if="view" class="connection-banner">
      <div class="actions">
        <button class="secondary" @click="leave">返回大厅</button
        ><button
          v-if="view"
          class="secondary"
          :aria-expanded="optionsOpen"
          @click="optionsOpen = !optionsOpen"
        >
          更多</button
        ><button
          v-if="status === 'connecting' || status === 'closed'"
          class="secondary"
          @click="leave"
        >
          停止重连
        </button>
      </div>
      <span role="status"
        ><template v-if="view">房间 {{ view.roomId }} · </template
        >{{
          {
            idle: "未连接",
            connecting: "正在连接…",
            open: "已连接",
            closed: "正在重连…",
          }[status]
        }}</span
      >
    </div>
    <p v-if="error" class="panel error" role="alert">
      {{ error }} <button class="secondary" @click="error = ''">关闭</button>
    </p>
    <ConnectionPanel
      v-if="!view"
      default-game="guandan"
      :connecting="status === 'connecting' || status === 'closed'"
      @enter="join"
      @cancel="leave"
    />
    <template v-else>
      <section v-if="optionsOpen" class="panel room-options">
        <label
          ><input
            v-model="sound"
            type="checkbox"
            true-value="true"
            false-value="false"
          />提示音</label
        ><label
          ><input
            v-model="vibration"
            type="checkbox"
            true-value="true"
            false-value="false"
          />振动</label
        >
      </section>
      <RoomActions
        :view="view"
        :usable="usable"
        :show-management="optionsOpen"
        @send="send"
      />
      <section v-if="view.phase !== 'lobby'" class="panel game-summary">
        <strong
          >掼蛋 · 第 {{ view.round }} 局 · 本局打
          {{ rankName(view.level) }}</strong
        >
        <span
          >A组 {{ rankName(view.levels[0]!) }} · B组
          {{ rankName(view.levels[1]!) }} · ♥{{
            rankName(view.level)
          }}
          逢人配</span
        >
      </section>
      <section
        v-if="view.phase === 'settle' || view.phase === 'over'"
        class="panel settlement"
        aria-live="polite"
      >
        <h3>{{ view.result }}</h3>
        <p>
          {{
            (view.finish ?? [])
              .map(
                (seat, index) =>
                  `${["头游", "二游", "三游", "末游"][index]}：${view?.seats[seat]?.name}`,
              )
              .join(" · ")
          }}
        </p>
        <p v-if="view.phase === 'settle'" class="muted">
          下一局打 {{ rankName(view.levels[view.playingTeam]!) }}
        </p>
      </section>
      <RoomLobby
        v-if="view.phase === 'lobby'"
        :room-id="view.roomId"
        game="guandan"
        :seats="view.seats"
        :my-seat="mySeat"
        :is-host="!!view.isHost"
        :host-name="view.hostName"
        :record-enabled="view.recordEnabled"
        :enabled="usable"
        @action="lobbyAction"
      />
      <div
        v-if="between && mySeat >= 0 && (view.phase !== 'lobby' || allReady)"
        class="round-actions actions"
      >
        <button
          v-if="view.phase !== 'lobby'"
          :disabled="!usable"
          @click="send('game.ready')"
        >
          {{ view.seats[mySeat]?.ready ? "取消准备" : "准备" }}
        </button>
        <button :disabled="!usable || !allReady" @click="send('game.start')">
          {{
            view.phase === "lobby"
              ? "开始游戏"
              : view.phase === "over"
                ? "重新开赛"
                : "开始下一局"
          }}
        </button>
        <small v-if="view.phase !== 'lobby'"
          >已准备 {{ view.seats.filter((s) => s.ready).length }}/4</small
        >
      </div>
      <div
        v-if="view.phase === 'play' || view.phase === 'return'"
        class="turn-guide"
        :class="{ mine: myTurn || mustReturn }"
        aria-live="polite"
      >
        {{ guide }}
      </div>
      <div
        v-if="view.phase !== 'lobby'"
        class="play-workspace"
        :class="{
          'has-hand': view.phase === 'play' || view.phase === 'return',
        }"
      >
        <section class="panel table-dock">
          <div class="table-heading">
            <strong>{{ history ? "上一墩" : "牌桌" }}</strong
            ><label
              ><input
                v-model="history"
                type="checkbox"
                :disabled="!view.previous.some(Boolean)"
              />查看上一墩</label
            >
          </div>
          <p v-if="history" class="history-note">
            回放中，返回当前牌桌后可继续出牌。
          </p>
          <div class="table">
            <article
              v-for="index in order"
              :key="index"
              class="seat"
              :class="{
                active:
                  !history && view.phase === 'play' && view.turn === index,
                mine: index === mySeat,
                biggest: !history && !!view.last && view.lastSeat === index,
              }"
            >
              <header>
                <strong>{{ player(index) }}</strong
                ><span v-if="!view.seats[index]?.online">离线</span>
              </header>
              <p class="muted">
                <template v-if="view.seats[index]?.place">{{
                  ["", "头游", "二游", "三游", "末游"][view.seats[index]!.place]
                }}</template
                ><template v-else>剩 {{ view.seats[index]?.count }} 张</template
                ><span v-if="between && view.seats[index]?.ready">
                  · 已准备</span
                >
              </p>
              <template v-if="displayedMoves?.[index]"
                ><p v-if="displayedMoves[index]?.pass" class="pass">过</p>
                <template v-else
                  ><p class="move-label">
                    {{ displayedMoves[index]?.pattern?.label }}
                  </p>
                  <GuandanCard
                    v-for="card in displayedMoves[index]?.cards"
                    :key="card.id"
                    :card="card"
                    :level="view.level"
                    readonly /></template
              ></template>
              <p v-else class="empty-move">
                {{
                  !history && view.phase === "play" && view.turn === index
                    ? view.last
                      ? "等待出牌"
                      : "领出"
                    : "—"
                }}
              </p>
            </article>
          </div>
        </section>
        <div
          v-if="view.phase === 'play' || view.phase === 'return'"
          class="hand-workspace"
        >
          <section v-if="view.phase === 'return'" class="panel tribute-panel">
            <h3>进贡与还贡</h3>
            <p v-for="(tribute, index) in view.tributes" :key="tribute.from">
              {{ view.seats[tribute.from]?.name }} →
              {{ view.seats[tribute.to]?.name }}：<GuandanCard
                :card="tribute.card"
                :level="view.level"
                readonly
              />
              {{ view.returned[index] ? "已还牌" : "待还牌" }}
            </p>
          </section>
          <section v-if="mySeat >= 0" class="panel hand-panel">
            <h3>
              我的手牌
              <small
                >{{ view.hand.length }} 张 · 已选
                {{ selected.length }} 张</small
              >
            </h3>
            <p v-if="!view.hand.length" class="muted">已出完，等待本局结束。</p>
            <div
              class="hand-cards"
              @pointerdown="pointerDown"
              @pointermove="gesture.move"
              @pointerup="gesture.up"
              @pointercancel="gesture.cancel"
              @lostpointercapture="gesture.cancel"
            >
              <GuandanCard
                v-for="card in view.hand"
                :key="card.id"
                :card="card"
                :level="view.level"
                :selected="selected.includes(card.id)"
                :disabled="!canSelect || pending"
                pointer-selection
                @toggle="toggle"
              />
            </div>
            <div class="actions hand-actions">
              <button
                v-if="mustReturn"
                :disabled="!usable || selected.length !== 1 || history"
                @click="send('game.return', { cardIds: selected })"
              >
                确认还贡
              </button>
              <template v-else
                ><button
                  :disabled="!usable || !myTurn || !selected.length || history"
                  @click="
                    send('game.play', {
                      cardIds: selected,
                      pattern: declaration,
                    })
                  "
                >
                  出牌</button
                ><button
                  class="secondary"
                  :disabled="!usable || !myTurn || !view.last || history"
                  @click="send('game.pass')"
                >
                  过
                </button></template
              >
              <button
                class="secondary"
                :disabled="!selected.length || pending"
                @click="selected = []"
              >
                清空
              </button>
            </div>
            <details v-if="!mustReturn" class="hand-tools">
              <summary>牌型选择</summary>
              <button
                class="secondary"
                :disabled="!usable || !selected.length || history"
                @click="send('game.analyze', { cardIds: selected })"
              >
                识别所选牌</button
              ><label v-if="patterns.length" class="pattern-label"
                >牌型<select v-model="declaration">
                  <option value="">自动选择最大合法牌型</option>
                  <option
                    v-for="pattern in patterns"
                    :key="pattern.key"
                    :value="pattern.key"
                  >
                    {{ pattern.label }}
                  </option>
                </select></label
              >
            </details>
          </section>
          <section v-else class="panel muted">观战中</section>
        </div>
      </div>
      <details class="panel records">
        <summary>
          {{
            view.recordEnabled && view.phase !== "lobby"
              ? "记牌器与对局记录"
              : "对局记录"
          }}
        </summary>
        <Record
          v-if="view.recordEnabled && view.record"
          :guandan="view.record"
        />
        <p v-for="(log, index) in logs.slice(-12)" :key="index">{{ log }}</p>
        <p v-if="!logs.length" class="muted">暂无对局记录</p>
      </details>
      <GameRules game="guandan" />
    </template>
  </div>
</template>
<style scoped>
.connection-banner,
.table-heading,
.game-summary,
.actions,
.seat header,
.room-options {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.connection-banner,
.table-heading,
.game-summary,
.seat header {
  justify-content: space-between;
}
.connection-banner {
  color: #26765c;
  font-size: 13px;
}
.connection-banner button {
  min-height: 36px;
  padding: 6px 10px;
  font-size: 12px;
}
.game-summary {
  padding: 12px 16px;
  font-size: 14px;
}
.game-summary span {
  font-size: 13px;
  color: var(--text-muted);
}
small,
.muted {
  color: var(--text-muted);
  font-size: 13px;
  font-weight: normal;
}
summary {
  cursor: pointer;
  font-size: 13px;
  color: var(--text-muted);
}
label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
.turn-guide {
  border-left: 4px solid #8da997;
  background: #edf5ef;
  border-radius: 8px;
  padding: 9px 12px;
  font-size: 14px;
}
.turn-guide.mine {
  border-color: #b37e14;
  background: #fff8dc;
}
.readiness {
  margin-bottom: 12px;
}
.seat-next {
  font-size: 13px;
  color: #315568;
  background: #e7f0f2;
  border-radius: 8px;
  padding: 10px 12px;
  margin-bottom: 12px;
}
.lobby-seats {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.lobby-seat {
  padding: 16px;
  background: #f2f7f4;
  border-radius: 12px;
  overflow-wrap: anywhere;
}
.lobby-seat.mine {
  outline: 2px solid #20856d;
}
.lobby-seat .actions {
  margin-top: 12px;
}
.round-actions {
  padding: 0 4px;
}
.play-workspace {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
  align-items: start;
}
.hand-workspace {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}
.table {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}
.table-heading {
  margin-bottom: 10px;
  font-size: 14px;
}
.table-heading label {
  font-size: 12px;
}
.seat {
  min-width: 0;
  padding: 8px;
  border: 2px solid transparent;
  border-radius: 12px;
  background: #edf5ef;
  overflow-wrap: anywhere;
}
.seat header {
  font-size: 13px;
}
.seat header span {
  font-size: 12px;
  color: #a15042;
}
.seat.active {
  border-color: #b37e14;
  background: #fff8dc;
}
.seat.biggest {
  border-color: #9062dd;
  background: #e2d3ff;
}
.seat.mine {
  box-shadow: inset 0 -3px #21846b;
}
.pass {
  color: #65796f;
  font-weight: 600;
  padding: 8px 0;
}
.move-label {
  font-size: 12px;
  margin: 4px 0;
}
.empty-move {
  padding: 10px 0;
  color: var(--text-muted);
  font-size: 13px;
}
.hand-cards {
  display: flex;
  flex-wrap: wrap;
  padding: 8px 0;
  touch-action: pan-y;
  user-select: none;
}
.hand-actions {
  margin-top: 8px;
}
.hand-tools {
  margin-top: 12px;
}
.hand-tools button,
.pattern-label {
  margin-top: 10px;
}
.pattern-label {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 13px;
}
select {
  flex: 1;
  min-width: 0;
  padding: 8px;
  border: 1px solid #cad9cf;
  border-radius: 8px;
  background: white;
  color: var(--text-main);
  font: inherit;
}
.settlement {
  background: #edf7ef;
  border-color: #a9c9ad;
}
.error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  color: var(--color-error);
}
.history-note {
  background: #e5eff3;
  padding: 8px;
  margin-bottom: 8px;
  font-size: 13px;
}
.records {
  font-size: 13px;
  line-height: 1.7;
}
@media (min-width: 760px) {
  .play-workspace.has-hand {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  }
}
@media (max-width: 759px) {
  .gd-view {
    gap: 10px;
  }
  .seat {
    padding: 6px;
  }
  .table-heading {
    font-size: 12px;
  }
}
</style>
