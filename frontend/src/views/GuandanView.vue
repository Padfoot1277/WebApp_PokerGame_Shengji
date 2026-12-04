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
import SeatIdentity from "../components/SeatIdentity.vue";
import FloatingFeedback from "../components/FloatingFeedback.vue";
import {
  tableMoves,
  passedOwnTurn,
  completedReturnNotice,
} from "../guandan/table";
import {
  handRows,
  handLayoutNames,
  nextHandLayout,
  type HandLayout,
} from "../guandan/hand-layout";
import GameRules from "../components/GameRules.vue";
import {
  redirectedRoom,
  enterRoom,
  clearInvitation,
  type RoomEntry,
} from "../services/room-entry";
import { seatOffsets } from "../utils/table";
import { rankName, type Card, type Message, type View } from "../guandan/types";

const view = ref<View | null>(null);
const error = ref("");
const selected = ref<number[]>([]);
const returnDialog = ref<HTMLDialogElement | null>(null);
const returnNotice = ref("");
const returnReceipts = ref<
  {
    giver: string;
    receiver: string;
    tribute: Card;
    returned: Card;
  }[]
>([]);
const returnLeader = ref("");
const returnLevel = ref(2);
watch(
  returnNotice,
  (notice) => {
    if (notice) returnDialog.value?.showModal();
    else returnDialog.value?.close();
  },
  { flush: "post" },
);
const handLayout = ref<HandLayout>("compact");
const rows = computed(() =>
  handRows(view.value?.hand ?? [], handLayout.value, view.value?.level ?? 2),
);
function cycleHandLayout() {
  gesture.cancel();
  handLayout.value = nextHandLayout(handLayout.value);
}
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
const mustTribute = computed(
  () =>
    view.value?.phase === "tribute" &&
    view.value.tributes.some((t) => t.from === mySeat.value && !t.submitted),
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
    (view.value?.phase === "play" || mustReturn.value || mustTribute.value),
);
const displayedMoves = computed(() => tableMoves(view.value, false));
const patternNames: Record<string, string> = {
  single: "单张",
  pair: "对子",
  triple: "三张",
  full: "三带二",
  straight: "顺子",
  pairs: "三连对",
  triples: "钢板",
  bomb: "炸弹",
  flush: "同花顺",
  kings: "四王炸",
};
const seatTags = computed(() =>
  [0, 1, 2, 3].map((index) => {
    const v = view.value;
    const tags: { key: string; text: string; label: string; tone?: string }[] =
      [];
    if (!v) return tags;
    if (
      (v.phase === "play" && v.turn === index) ||
      (v.phase === "tribute" &&
        v.tributes.some((t) => t.from === index && !t.submitted)) ||
      (v.phase === "return" &&
        v.tributes.some((t, i) => t.to === index && !v.returned[i]))
    )
      tags.push({ key: "turn", text: "⏳", label: "轮到", tone: "turn" });
    const seat = v.seats[index];
    if (seat?.place) {
      const label =
        ["", "头游", "二游", "三游", "末游"][seat.place] || "已出完";
      tags.push({
        key: "place",
        text: seat.count === 0 ? `✓ ${label}` : label,
        label: seat.count === 0 ? `已出完，${label}` : label,
        tone: "finished",
      });
    }
    const pattern = displayedMoves.value?.[index]?.pattern;
    if (pattern && !displayedMoves.value?.[index]?.pass) {
      const label = patternNames[pattern.kind] || "出牌";
      tags.push({ key: "pattern", text: label, label });
    }
    if (between.value && seat?.ready)
      tags.push({ key: "ready", text: "已准备", label: "已准备" });
    if (!seat?.online)
      tags.push({ key: "offline", text: "📴 离线", label: "离线" });
    return tags;
  }),
);
const guide = computed(() => {
  const v = view.value;
  if (!v) return "";
  if (v.phase === "lobby") return "对家同队，四人入座并准备后即可开始。";
  if (v.phase === "tribute")
    return mustTribute.value
      ? "请选一张最大的非逢人配牌，点击确认进贡。"
      : "等待" +
          v.tributes
            .filter((t) => !t.submitted)
            .map((t) => player(t.from))
            .join("、") +
          "确认进贡；全部确认后交付贡牌。";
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
  return name || `座位 ${seat + 1}`;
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
    const returned = completedReturnNotice(old, message.state);
    if (returned) {
      returnReceipts.value = message.state.tributes.flatMap((tribute) =>
        tribute.returned
          ? [
              {
                giver: player(tribute.from),
                receiver: player(tribute.to),
                tribute: tribute.card,
                returned: tribute.returned,
              },
            ]
          : [],
      );
      returnLeader.value = player(message.state.turn);
      returnLevel.value = message.state.level;
      returnNotice.value = returned;
    } else if (
      old?.roomId !== message.state.roomId ||
      old?.round !== message.state.round ||
      message.state.phase !== "play"
    ) {
      returnNotice.value = "";
    }
    if (
      !old ||
      old.round !== message.state.round ||
      old.phase !== message.state.phase ||
      passedOwnTurn(old, message.state) ||
      (message.state.phase === "tribute" &&
        message.state.tributes.some(
          (t) => t.from === message.state.mySeat && t.submitted,
        ))
    ) {
      selected.value = [];
    } else
      selected.value = selected.value.filter((id) =>
        message.state.hand.some((c) => c.id === id),
      );
    if (
      message.state.notice &&
      message.state.notice !== old?.notice &&
      !message.state.exchangeLog?.includes(message.state.notice)
    )
      logs.value = [...logs.value, message.state.notice].slice(-50);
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
  returnNotice.value = "";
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
    : mustReturn.value || mustTribute.value
      ? [id]
      : [...selected.value, id];
}
const gesture = createSelectionGesture({
  enabled: () => canSelect.value && !pending.value && status.value === "open",
  single: () => mustReturn.value || mustTribute.value,
  selected: () => selected.value,
  cards: () => rows.value.flatMap((row) => row.cards.map((c) => c.id)),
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
    <dialog
      ref="returnDialog"
      class="return-dialog"
      aria-labelledby="return-dialog-title"
      aria-describedby="return-dialog-message"
      @close="returnNotice = ''"
    >
      <header class="return-heading">
        <span class="return-check" aria-hidden="true">✓</span>
        <h3 id="return-dialog-title">进贡与还贡完成</h3>
      </header>
      <div id="return-dialog-message" class="return-message">
        <div v-if="returnReceipts.length" class="return-receipts">
          <article
            v-for="(receipt, index) in returnReceipts"
            :key="index"
            class="exchange-pair"
          >
            <div class="return-receipt tribute-receipt">
              <p class="receipt-route">
                <strong>{{ receipt.giver }}</strong>
                <span>进贡给</span>
                <strong>{{ receipt.receiver }}</strong>
              </p>
              <GuandanCard
                :card="receipt.tribute"
                :level="returnLevel"
                readonly
              />
            </div>
            <div class="return-receipt">
              <p class="receipt-route">
                <strong>{{ receipt.receiver }}</strong>
                <span>还牌给</span>
                <strong>{{ receipt.giver }}</strong>
              </p>
              <GuandanCard
                :card="receipt.returned"
                :level="returnLevel"
                readonly
              />
            </div>
          </article>
        </div>
        <p v-else>{{ returnNotice }}</p>
        <p v-if="returnReceipts.length" class="return-leader">
          {{ returnLeader }} 先出牌
        </p>
      </div>
      <form method="dialog"><button autofocus>知道了</button></form>
    </dialog>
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
    <FloatingFeedback :error-message="error" />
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
        v-if="['play', 'tribute', 'return'].includes(view.phase)"
        class="turn-guide"
        :class="{ mine: myTurn || mustReturn || mustTribute }"
        aria-live="polite"
      >
        {{ guide }}
      </div>
      <div
        class="play-workspace"
        :class="{
          'has-table': view.phase !== 'lobby',
        }"
      >
        <section v-if="view.phase !== 'lobby'" class="panel table-dock">
          <div class="table-heading"><strong>牌桌</strong></div>
          <div class="table">
            <article
              v-for="index in order"
              :key="index"
              class="seat"
              :class="{
                active: view.phase === 'play' && view.turn === index,
                mine: index === mySeat,
                biggest: !!view.last && view.lastSeat === index,
                finished:
                  !!view.seats[index]?.place && view.seats[index]?.count === 0,
              }"
            >
              <header>
                <SeatIdentity
                  :name="player(index)"
                  :tags="seatTags[index] ?? []"
                />
                <span
                  class="remaining-count"
                  :aria-label="`剩余 ${view.seats[index]?.count ?? 0} 张牌`"
                  >{{ view.seats[index]?.count ?? 0 }}</span
                >
              </header>
              <template v-if="displayedMoves?.[index]"
                ><p v-if="displayedMoves[index]?.pass" class="pass">过</p>
                <template v-else
                  ><GuandanCard
                    v-for="card in displayedMoves[index]?.cards"
                    :key="card.id"
                    :card="card"
                    :level="view.level"
                    readonly /></template
              ></template>
              <p
                v-else-if="
                  view.seats[index]?.place && view.seats[index]?.count === 0
                "
                class="finished-note"
              >
                ✓ 已出完
              </p>
              <p
                v-else-if="view.phase === 'play' && view.turn === index"
                class="empty-move"
              >
                {{ view.last ? "等待出牌" : "领出" }}
              </p>
            </article>
          </div>
        </section>
        <div class="hand-workspace">
          <section
            v-if="
              ['play', 'tribute', 'return'].includes(view.phase) && mySeat >= 0
            "
            class="panel hand-panel"
          >
            <header class="hand-heading">
              <h3>我的手牌</h3>
              <button
                class="secondary layout-switch"
                :aria-label="`手牌排列：${handLayoutNames[handLayout]}；点击切换为${handLayoutNames[nextHandLayout(handLayout)]}`"
                @click="cycleHandLayout"
              >
                ↻ {{ handLayoutNames[handLayout] }}
              </button>
            </header>
            <p v-if="!view.hand.length" class="muted">已出完，等待本局结束。</p>
            <div
              v-if="view.hand.length"
              class="hand-cards"
              :class="{ grouped: handLayout !== 'compact' }"
              @pointerdown="pointerDown"
              @pointermove="gesture.move"
              @pointerup="gesture.up"
              @pointercancel="gesture.cancel"
              @lostpointercapture="gesture.cancel"
            >
              <div v-for="row in rows" :key="row.key" class="hand-row">
                <div class="card-line">
                  <GuandanCard
                    v-for="card in row.cards"
                    :key="card.id"
                    :card="card"
                    :level="view.level"
                    :selected="selected.includes(card.id)"
                    :disabled="!canSelect || pending"
                    pointer-selection
                    @toggle="toggle"
                  />
                </div>
              </div>
            </div>
            <div class="actions hand-actions">
              <button
                v-if="mustTribute"
                :disabled="!usable || selected.length !== 1"
                @click="send('game.tribute', { cardIds: selected })"
              >
                确认进贡
              </button>
              <button
                v-else-if="mustReturn"
                :disabled="!usable || selected.length !== 1"
                @click="send('game.return', { cardIds: selected })"
              >
                确认还贡
              </button>
              <template v-else-if="view.phase === 'play'"
                ><button
                  :disabled="!usable || !myTurn || !selected.length"
                  @click="
                    send('game.play', {
                      cardIds: selected,
                    })
                  "
                >
                  出牌</button
                ><button
                  class="secondary"
                  :disabled="!usable || !myTurn || !view.last"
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
          </section>
          <section
            v-else-if="['play', 'tribute', 'return'].includes(view.phase)"
            class="panel muted"
          >
            观战中
          </section>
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
            <h4 v-if="view.exchangeLog?.length">本局进贡与还贡</h4>
            <p
              v-for="(event, index) in view.exchangeLog ?? []"
              :key="`exchange-${index}`"
            >
              {{ event }}
            </p>
            <h4 v-if="view.exchangeLog?.length && logs.length">其他对局消息</h4>
            <p v-for="(log, index) in logs.slice(-12)" :key="index">
              {{ log }}
            </p>
            <p v-if="!logs.length && !view.exchangeLog?.length" class="muted">
              暂无对局记录
            </p>
          </details>
          <GameRules game="guandan" />
        </div>
      </div>
    </template>
  </div>
</template>
<style scoped>
.return-dialog {
  position: fixed;
  inset: 0;
  margin: auto;
  width: min(420px, calc(100vw - 32px));
  height: fit-content;
  max-height: calc(100dvh - 48px);
  overflow: auto;
  box-sizing: border-box;
  border: 1px solid #dce5dc;
  border-radius: 20px;
  padding: 24px;
  color: var(--text-main);
  background: #fff;
  box-shadow: 0 20px 64px #142c2333;
}
.return-dialog::backdrop {
  background: #142c2366;
  backdrop-filter: blur(3px);
}
.return-heading {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 20px;
}
.return-check {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  border-radius: 50%;
  background: #e8f3ec;
  color: #23785f;
  font-size: 20px;
  font-weight: 700;
}
.return-dialog h3 {
  margin: 0;
  font-size: 19px;
}
.return-message {
  line-height: 1.7;
  overflow-wrap: anywhere;
}
.return-receipts {
  display: grid;
  gap: 12px;
}
.exchange-pair {
  border: 1px solid #dce5dc;
  border-radius: 12px;
  overflow: hidden;
}
.return-receipt {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  background: #edf5ef;
}
.tribute-receipt {
  background: #faf7ef;
  border-bottom: 1px solid #e0e8e1;
}
.receipt-route {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  column-gap: 6px;
  min-width: 0;
  margin: 0;
  font-size: 14px;
}
.receipt-route span {
  font-size: 12px;
  color: var(--text-muted);
}
.receipt-route strong {
  overflow-wrap: anywhere;
}
.return-receipt :deep(.gd-card) {
  flex-shrink: 0;
  margin: 0;
  min-width: 48px;
  height: 48px;
}
.return-receipt :deep(.gd-card .rank) {
  font-size: 20px;
}
.return-leader {
  margin: 14px 0 0;
  text-align: center;
  color: var(--text-muted);
  font-size: 13px;
}
.return-dialog form {
  margin-top: 20px;
}
.return-dialog form button {
  width: 100%;
  min-height: 44px;
  border-radius: 10px;
}
.connection-banner,
.table-heading,
.game-summary,
.actions,
.room-options {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.connection-banner,
.table-heading,
.game-summary {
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
.table-dock {
  position: sticky;
  top: env(safe-area-inset-top, 0px);
  z-index: 3;
  max-height: 60vh;
  max-height: 60svh;
  overflow: auto;
  box-shadow: 0 5px 18px #193c2420;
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
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 6px;
  margin-bottom: 6px;
  font-size: 13px;
}
.seat :deep(.seat-identity) {
  gap: 4px;
}
.seat :deep(.has-tags .nickname) {
  max-width: min(65%, calc(100% - 28px));
}
.remaining-count {
  padding: 3px 7px;
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.78);
  color: #466557;
  font-size: 12px;
  line-height: 1.3;
  white-space: nowrap;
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
.seat.finished {
  background: #e7e9eb;
  border-color: #c4c9ce;
  color: #59636d;
}
.seat.finished.biggest {
  border-color: #9062dd;
}
.seat.finished.mine {
  box-shadow: inset 0 -3px #9aa3ab;
}
.seat.finished .remaining-count,
.seat.finished :deep(.chip.finished) {
  background: #d1d6db;
  color: #394550;
  font-weight: 700;
}
.finished-note {
  padding: 10px 0;
  color: #4b5864;
  font-size: 14px;
  font-weight: 600;
}
.pass {
  color: #65796f;
  font-weight: 600;
  padding: 8px 0;
}
.empty-move {
  padding: 10px 0;
  color: var(--text-muted);
  font-size: 13px;
}
.hand-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.hand-heading h3 {
  margin: 0;
}
.layout-switch {
  font-size: 12px;
  min-height: 32px;
  padding: 6px 8px;
}
.hand-cards {
  padding: 8px 0;
  touch-action: pan-y;
  user-select: none;
}
.hand-cards.grouped {
  display: grid;
  gap: 6px;
}
.hand-row {
  min-width: 0;
}
.card-line {
  display: flex;
  flex-wrap: wrap;
  min-width: 0;
}
.hand-actions {
  margin-top: 8px;
}
.settlement {
  background: #edf7ef;
  border-color: #a9c9ad;
}

.records {
  font-size: 13px;
  line-height: 1.7;
}
@media (min-width: 760px) {
  .play-workspace.has-table {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  }
}
@media (max-width: 759px) {
  .gd-view {
    gap: 10px;
  }
  .play-workspace {
    display: contents;
  }
  .seat {
    padding: 6px;
  }
  .remaining-count {
    padding: 2px 4px;
    font-size: 11px;
  }
  .table-heading {
    font-size: 12px;
  }
}
</style>
