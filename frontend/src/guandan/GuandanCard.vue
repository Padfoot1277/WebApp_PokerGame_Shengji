<script setup lang="ts">
import type { Card } from "./types";
import { rankName } from "./types";
import { suitToSymbol } from "../utils/card";
defineProps<{
  card: Card;
  level: number;
  selected?: boolean;
  readonly?: boolean;
  disabled?: boolean;
  pointerSelection?: boolean;
}>();
defineEmits<{ toggle: [id: number] }>();
</script>
<template>
  <component
    :is="readonly ? 'span' : 'button'"
    class="card gd-card"
    :class="{
      selected,
      level: card.rank === level,
      wild: card.rank === level && card.suit === 'H',
      red: ['H', 'D'].includes(card.suit),
      joker: card.rank >= 15,
    }"
    :disabled="!readonly && disabled"
    :data-card-id="readonly ? undefined : card.id"
    :aria-pressed="readonly ? undefined : !!selected"
    :aria-label="`${suitToSymbol(card.suit).symbol}${rankName(card.rank)}${card.suit === 'H' && card.rank === level ? ' 逢人配' : ''}`"
    @click="
      !readonly &&
      (!pointerSelection || $event.detail === 0) &&
      $emit('toggle', card.id)
    "
  >
    <span class="suit">{{
      card.rank < 15 ? suitToSymbol(card.suit).symbol : ""
    }}</span
    ><span class="rank">{{ rankName(card.rank) }}</span
    ><small v-if="card.suit === 'H' && card.rank === level">配</small>
  </component>
</template>
<style scoped>
.gd-card {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 2px;
  min-width: 40px;
  height: 44px;
  margin: 3px 2px;
  padding: 3px 6px;
  border: 1px solid #c3cec6;
  border-radius: 6px;
  background: #fff;
  color: #111;
  vertical-align: middle;
  transition:
    transform 0.1s,
    background 0.15s;
}
.rank {
  font-size: var(--hand-rank-size);
  font-weight: 500;
}
.suit {
  font-size: var(--hand-suit-size);
}
.red .suit {
  color: #e53935;
}
.joker .rank {
  font-size: 13px;
}
.level,
.joker {
  border: 2px solid #e4bd37;
}
.wild {
  background: #fff9e6;
}
.selected {
  background: #ecf7ef;
  border: 2px solid #379b80;
  transform: translateY(-4px);
}
small {
  position: absolute;
  right: 0;
  top: -7px;
  padding: 0 3px;
  color: #fff;
  background: #a45c28;
  border-radius: 3px;
  font-size: 10px;
}
.gd-card:focus-visible {
  outline: 3px solid #cb9e2e;
  outline-offset: 2px;
}
span.gd-card {
  height: 32px;
  min-width: 32px;
  padding: 2px 5px;
}
span.gd-card .rank {
  font-size: 16px;
}
span.gd-card .suit {
  font-size: 14px;
}
</style>
