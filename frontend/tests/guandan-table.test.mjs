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
const types = load(readFileSync(new URL("../src/guandan/types.ts", import.meta.url), "utf8")).exports;
const layout = load(readFileSync(new URL("../src/guandan/hand-layout.ts", import.meta.url), "utf8"), { require: () => types }).exports;
function move(ranks, kind, rank) {
  return { pass: false, cards: ranks.map((rank, id) => ({ id, rank, suit: id % 2 ? "H" : "S" })), pattern: { kind, rank } };
}

test("return receipt notice reaches every seat once after delivery, without replaying old rounds", () => {
  const before = {roomId:"r",round:2,phase:"return"};
  const notice = "甲向乙还♠2；丙向丁还♥3。还贡完成，由乙领出。";
  const after = {...before,phase:"play",exchangeLog:["进贡完成",notice],notice};
  for (const mySeat of [-1,0,1,2,3]) {
    assert.equal(table.completedReturnNotice({...before,mySeat},{...after,mySeat}),notice);
  }
  assert.equal(table.completedReturnNotice(after,after),"");
  assert.equal(table.completedReturnNotice(null,after),"");
  assert.equal(table.completedReturnNotice({...before,phase:"tribute"},before),"");
  assert.equal(table.completedReturnNotice(before,{...after,roomId:"other"}),"");
  assert.equal(table.completedReturnNotice(before,{...after,round:3}),"");
  assert.equal(table.completedReturnNotice(before,{...after,exchangeLog:[]}),notice);
});

test("hand layout cycles through compact, rank rows and suit rows without changing cards", () => {
  const cards = [
    {id:0,suit:"S",rank:3},{id:1,suit:"H",rank:3},
    {id:2,suit:"D",rank:2},{id:3,suit:"SJ",rank:15},
    {id:4,suit:"BJ",rank:16},{id:5,suit:"S",rank:14},
  ];
  const before = JSON.stringify(cards);
  let mode = "compact";
  assert.deepEqual(Array.from(layout.handRows(cards, mode, 3)[0].cards, c=>c.id), [0,1,2,3,4,5]);
  mode = layout.nextHandLayout(mode);
  const ranks = layout.handRows(cards, mode, 3);
  assert.deepEqual(Array.from(ranks, row=>row.key), ["special","rank-14","rank-2"]);
  assert.deepEqual(Array.from(ranks[0].cards, c=>c.rank), [16,15,3,3]);
  assert.deepEqual(Array.from(ranks.flatMap(row=>row.cards), c=>c.id).sort(), [0,1,2,3,4,5]);
  mode = layout.nextHandLayout(mode);
  const suits = layout.handRows(cards, mode, 3);
  assert.deepEqual(Array.from(suits, row=>row.key), ["special","S","D"]);
  assert.deepEqual(Array.from(suits[0].cards, c=>c.rank), [16,15,3,3]);
  assert.deepEqual(Array.from(suits.flatMap(row=>row.cards), c=>c.id).sort(), [0,1,2,3,4,5]);
  assert.equal(layout.nextHandLayout(mode), "compact");
  assert.equal(JSON.stringify(cards), before);
});

test("only an authoritative own pass clears selection; later snapshots do not clear preselection", () => {
  const before = {roomId:"r",round:1,mySeat:0,turn:0,moves:[null,null,null,null]};
  const after = {...before,turn:1,moves:[{pass:true,cards:[]},null,null,null]};
  assert.equal(table.passedOwnTurn(before,after),true);
  assert.equal(table.passedOwnTurn(before,{...after,turn:0}),false);
  assert.equal(table.passedOwnTurn(before,{...after,moves:before.moves}),false);
  assert.equal(table.passedOwnTurn(after,{...after,turn:2}),false);
  assert.equal(table.passedOwnTurn(before,{...after,roomId:"other"}),false);
});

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
