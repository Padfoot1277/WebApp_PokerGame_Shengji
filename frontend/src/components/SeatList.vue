<script setup lang="ts">
import { computed } from "vue";
import { useGameStore } from "../store/game";
import RoomLobby from "./RoomLobby.vue";
const game = useGameStore();
const seats = computed(() =>
  (game.view?.seats ?? []).map((s) => ({ ...s, occupied: !!s.uid })),
);
</script>
<template>
  <RoomLobby
    v-if="game.view"
    :room-id="game.view.roomId"
    game="upgrade"
    :seats="seats"
    :my-seat="game.view.mySeat"
    :is-host="!!game.view.isHost"
    :host-name="game.view.hostName"
    :record-enabled="!game.view.hideRecord"
    :enabled="game.wsStatus === 'open' && !game.pending"
    @action="(type, payload) => game.sendEvent(type, payload ?? {})"
  />
</template>
