<script setup lang="ts">
import ConnectionPanel from "../components/ConnectionPanel.vue";
import SeatList from "../components/SeatList.vue";
import { enterRoom } from "../services/room-entry";
import { useGameStore } from "../store/game";
const game = useGameStore();
</script>

<template>
  <div class="view-container">
    <ConnectionPanel
      v-if="!game.view"
      :connecting="game.wsStatus === 'connecting' || game.wsStatus === 'closed'"
      @enter="enterRoom"
      @cancel="game.disconnect()"
    />

    <SeatList v-if="game.view" />
  </div>
</template>
