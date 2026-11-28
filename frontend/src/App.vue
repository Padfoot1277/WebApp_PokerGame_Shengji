<script setup lang="ts">
import {
  computed,
  onMounted,
  onUnmounted,
  ref,
  defineAsyncComponent,
  watch,
} from "vue";
import { useGameStore } from "./store/game";
import RoomView from "./views/RoomView.vue";
import GameView from "./views/GameView.vue";
import SessionPanel from "./components/SessionPanel.vue";
import MessageLatestPanel from "./components/MessageLatestPanel.vue";
import GameRules from "./components/GameRules.vue";
const ArchiveView = defineAsyncComponent(
  () => import("./views/ArchiveView.vue"),
);
const route = ref(location.hash);
const GuandanView = defineAsyncComponent(
  () => import("./views/GuandanView.vue"),
);
const showingGuandan = computed(() => route.value === "#/guandan");
const showingArchive = computed(
  () => route.value === "#/archives" || route.value.startsWith("#/archives/"),
);
function syncRoute() {
  route.value = location.hash;
}
onUnmounted(() => window.removeEventListener("hashchange", syncRoute));
const game = useGameStore();
watch(showingGuandan, (value) => {
  if (value) {
    game.disconnect();
    game.view = null;
    game.messages = [];
  }
});
const inGame = computed(() => game.view && game.view.phase !== "lobby");
onMounted(() => {
  window.addEventListener("hashchange", syncRoute);
  const url = sessionStorage.getItem("shengji-url");
  const invited = new URLSearchParams(location.search).get("room");
  const matching =
    !invited || (url && new URL(url).searchParams.get("room") === invited);
  if (url && matching && !showingArchive.value && !showingGuandan.value)
    game.connect(url);
});
</script>
<template>
  <div class="app-root">
    <ArchiveView v-if="showingArchive" :id="route.split('/')[2] || ''" />
    <GuandanView v-else-if="showingGuandan" />
    <template v-else>
      <SessionPanel v-if="game.view" /><GameView v-if="inGame" /><RoomView
        v-else
      /><MessageLatestPanel v-if="!inGame && game.messages.length" />
      <div v-if="game.view" class="rules-container">
        <GameRules game="upgrade" />
      </div>
    </template>
  </div>
</template>
<style scoped>
.rules-container {
  width: 100%;
  max-width: 1200px;
  margin: 0 auto;
  padding: 0 12px 16px;
}
</style>
