import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";
import ts from "typescript";

function load(source, extra = {}) {
  const exports = {};
  const context = vm.createContext({ exports, ...extra });
  vm.runInContext(ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  }).outputText, context);
  return context;
}
const table = load(readFileSync(new URL("../src/guandan/table.ts", import.meta.url), "utf8")).exports;
function move(ranks, kind, rank) {
  return { pass: false, cards: ranks.map((rank, id) => ({ id, rank, suit: id % 2 ? "H" : "S" })), pattern: { kind, rank } };
}

test("played cards group equal ranks, put the triple first and respect low A runs", () => {
  for (const [input, expected] of [
    [move([9,7,7,9,9], "full", 9), [9,9,9,7,7]],
    [move([3,2,2,3,4,4], "pairs", 4), [2,2,3,3,4,4]],
    [move([3,14,2,14,3,2], "pairs", 3), [14,14,2,2,3,3]],
    [move([14,2,14,2,14,2], "triples", 2), [14,14,14,2,2,2]],
    [move([14,11,13,10,12], "straight", 14), [10,11,12,13,14]],
    [move([16,15,16,15], "kings", 16), [15,15,16,16]],
  ]) {
    const before = JSON.stringify(input);
    const sorted = table.orderedPlayedCards(input);
    assert.deepEqual(Array.from(sorted, card => card.rank), expected);
    assert.deepEqual(Array.from(sorted, card => card.id).sort((a,b)=>a-b), input.cards.map(c=>c.id));
    assert.equal(JSON.stringify(input), before);
  }
});

test("only the current turn's old cards clear, while history and settlement keep all cards", () => {
  const moves = [move([9,7,7,9,9], "full", 9), null, move([3,2,2,3,4,4], "pairs", 4), { pass: true, cards: [] }];
  const view = { phase: "play", turn: 2, mySeat: 0, moves, previous: moves };
  const before = JSON.stringify(view);
  assert.equal(table.tableMoves(view, false)[2], null);
  assert.deepEqual(Array.from(table.tableMoves(view, false)[0].cards, c => c.rank), [9,9,9,7,7]);
  assert.ok(table.tableMoves(view, true)[2]);
  assert.equal(JSON.stringify(view), before);
  view.turn = 3;
  assert.equal(table.tableMoves(view, false)[3], null);
  assert.ok(table.tableMoves(view, false)[2]);
  view.phase = "settle";
  assert.ok(table.tableMoves(view, false)[3]);
});

test("shared error toast supports Guandan messages without reacting to Upgrade state", () => {
  const props = { errorMessage: "" }, watchers = [], timers = new Map();
  let serial = 0;
  const game = { messages: [], view: null, wsStatus: "open" };
  const script = readFileSync(new URL("../src/components/FloatingFeedback.vue", import.meta.url), "utf8").match(/<script setup lang="ts">([\s\S]*?)<\/script>/)[1];
  const ctx = load(script, {
    defineProps: () => props,
    require: name => name === "vue" ? {
      ref: value => ({ value }), onUnmounted() {},
      watch: (source, callback, options) => { watchers.push({source, callback}); if (options?.immediate) callback(source()); },
    } : name.includes("store") ? { useGameStore: () => game } : { floatingFeedback: () => ["普通提示"] },
    setTimeout: (callback, ms) => { timers.set(++serial, {callback, ms}); return serial; },
    clearTimeout: id => timers.delete(id),
  });
  const external = watchers.at(-1);
  props.errorMessage = "不能压过当前出牌"; external.callback(props.errorMessage);
  const lines = () => Array.from(vm.runInContext("lines.value", ctx));
  assert.deepEqual(lines(), [props.errorMessage]);
  watchers[0].callback("closed"); watchers[1].callback({});
  assert.deepEqual(lines(), [props.errorMessage]);
  assert.equal([...timers.values()][0].ms, 3200);
  [...timers.values()][0].callback(); assert.deepEqual(lines(), []);
  props.errorMessage = undefined;
  watchers[2].callback({ level: "error", text: "非法出牌 (INVALID_PLAY)" });
  assert.deepEqual(lines(), ["非法出牌"]);
});
