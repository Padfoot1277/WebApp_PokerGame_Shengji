import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { webcrypto } from "node:crypto";
import vm from "node:vm";
import ts from "typescript";

function setup() {
  const storage = new Map();
  const timers = new Map();
  let timer = 0;
  class Socket {
    static OPEN = 1;
    static instances = [];
    readyState = 1;
    sent = [];
    constructor(url) { this.url = url; Socket.instances.push(this); }
    send(raw) { this.sent.push(JSON.parse(raw)); }
    close() { this.readyState = 3; }
    message(value) { this.onmessage?.({ data: JSON.stringify(value) }); }
  }
  const context = {
    exports: {},
    require: (name) => { if(name.includes('room-history')) return {rememberRoom(){}};assert.equal(name, "vue"); return { ref: value => ({ value }) }; },
    WebSocket: Socket, URL, crypto: webcrypto,
    sessionStorage: {
      getItem: key => storage.get(key) ?? null,
      setItem: (key, value) => storage.set(key, value),
      removeItem: key => storage.delete(key),
    },
    localStorage: {
      getItem: key => storage.get("local:"+key) ?? null,
      setItem: (key, value) => storage.set("local:"+key, value),
      removeItem: key => storage.delete("local:"+key),
    },
    setTimeout: fn => { timers.set(++timer, fn); return timer; },
    clearTimeout: id => timers.delete(id),
  };
  vm.runInNewContext(ts.transpileModule(readFileSync(new URL("../src/guandan/connection.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  }).outputText, context);
  const messages = [];
  const connection = context.exports.createConnection(m => messages.push(m));
  const address = "ws://localhost/ws/guandan?room=test";
  connection.connect(address);
  const socket = Socket.instances[0];
  socket.message({ type: "hello", token: "guandan-identity", uid: "me", name: "me" });
  return { connection, socket, Socket, messages, timers, storage, address };
}

test("guandan reconnect resends the original request and ignores unrelated acknowledgements", () => {
  const s = setup();
  assert.equal(s.connection.send("game.play", {cardIds: [1]}), true);
  const original = s.socket.sent[0];
  s.socket.message({type: "ack", reqId: "stale", ok: true});
  assert.equal(s.connection.pending.value, true);
  s.socket.onclose({code: 1006});
  assert.equal(s.connection.status.value, "closed");
  assert.equal(s.timers.size, 1);
  const callback = [...s.timers.values()][0]; s.timers.clear(); callback();
  const replacement = s.Socket.instances.at(-1);
  assert.equal(new URL(replacement.url).searchParams.get("token"), "guandan-identity");
  replacement.message({type: "hello", token: "guandan-identity", uid: "me", name: "me"});
  assert.equal(JSON.stringify(replacement.sent[0]), JSON.stringify(original));
  replacement.message({type: "ack", reqId: original.reqId, ok: true});
  assert.equal(s.connection.pending.value, false);
  assert.equal(s.timers.size, 0);
});

test("guandan close cancels retries and stale socket callbacks", () => {
  const s = setup();
  s.connection.send("game.ready");
  s.connection.close();
  const before = s.messages.length;
  s.socket.message({type: "notice", message: "old"});
  s.socket.onclose({code: 1006});
  assert.equal(s.messages.length, before);
  assert.equal(s.timers.size, 0);
  assert.equal(s.connection.status.value, "idle");
  assert.equal(s.connection.pending.value, false);
});

test("expired guandan identity is cleared without touching upgrade identity", () => {
  const s = setup();
  s.storage.set("shengji-token", "upgrade-identity");
  s.socket.onclose({code: 4003});
  assert.equal(s.storage.has("guandan-token"), false);
  assert.equal(s.storage.has("guandan-url"), false);
  assert.equal(s.storage.get("shengji-token"), "upgrade-identity");
  assert.equal(s.connection.status.value, "idle");
  assert.equal(s.timers.size, 0);
  assert.equal(s.messages.at(-1).type, "error");
});

test("closing a tab preserves room identity while other rooms and nicknames get separate identities", () => {
  const s=setup();s.connection.close();
  for(const key of [...s.storage.keys()]) if(!key.startsWith("local:")) s.storage.delete(key);
  s.connection.connect(s.address);
  assert.equal(new URL(s.Socket.instances.at(-1).url).searchParams.get("token"),"guandan-identity");
  s.connection.connect("ws://localhost/ws/guandan?room=different");
  assert.equal(new URL(s.Socket.instances.at(-1).url).searchParams.has("token"),false);
  s.connection.connect(s.address+"&name=another-player");
  assert.equal(new URL(s.Socket.instances.at(-1).url).searchParams.has("token"),false);
  s.connection.connect("ws://another-server/ws/guandan?room=test");
  assert.equal(new URL(s.Socket.instances.at(-1).url).searchParams.has("token"),false);
});

test("explicit logout removes only the current identity including its legacy migration token", () => {
  const s=setup();s.storage.set("local:unrelated","keep");
  s.connection.forget();s.connection.close();s.connection.connect(s.address);
  assert.equal(new URL(s.Socket.instances.at(-1).url).searchParams.has("token"),false);
  assert.equal(s.storage.get("local:unrelated"),"keep");
});

test("logout recognizes the same saved identity despite different connection parameters",()=>{
  const s=setup();assert.equal(s.storage.get("local:guandan-last-url"),s.address);
  s.connection.forget(s.address+"&unused=1");
  assert.equal(s.storage.has("local:guandan-last-url"),false);
});

function loadUtility(name) {
  const context={exports:{},require:()=>({})};
  vm.runInNewContext(ts.transpileModule(readFileSync(new URL(`../src/guandan/${name}.ts`,import.meta.url),"utf8"),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText,context);
  return context.exports;
}
test("guandan selection commits on release, paints skipped cards, and cancels for vertical scroll", () => {
  const {createSelectionGesture}=loadUtility("selection");let selected=[];
  const g=createSelectionGesture({enabled:()=>true,single:()=>false,selected:()=>selected,cards:()=>[1,2,3,4],update:ids=>selected=Array.from(ids),hit:p=>p.clientX>=0 && p.clientX<80 ? Math.floor(p.clientX/20)+1 : null});
  // Native PointerEvent properties are inherited getters, not enumerable fields.
  const p=(x,y=0)=>Object.create({pointerId:1,clientX:x,clientY:y});
  g.down(p(1));assert.deepEqual(selected,[]);g.up(p(1));assert.deepEqual(selected,[1]);
  g.down(p(1));g.move(p(61));assert.deepEqual(selected,[]);g.up(p(61));
  g.down(p(1));g.move(p(61));assert.deepEqual(selected,[1,2,3,4]);g.move(p(62,90));assert.deepEqual(selected,[]);g.up(p(62,90));assert.deepEqual(selected,[]);
  g.down(p(1));g.move(p(41));g.cancel();assert.deepEqual(selected,[]);
});
test("return tribute selection allows one card and scrolling never toggles it", () => {
  const {createSelectionGesture}=loadUtility("selection");let selected=[1];let enabled=true;
  const g=createSelectionGesture({enabled:()=>enabled,single:()=>true,selected:()=>selected,cards:()=>[1,2],update:ids=>selected=Array.from(ids),hit:p=>p.clientX<20 ? 1:2});
  const p=(x,y=0)=>({pointerId:1,clientX:x,clientY:y});
  g.down(p(21));g.up(p(21));assert.deepEqual(selected,[2]);
  g.down(p(1));g.move(p(1,40));g.up(p(1,40));assert.deepEqual(selected,[2]);
  enabled=false;assert.equal(g.down(p(1)),false);
});
test("turn reminder signals only our actionable turn or outstanding tribute return", () => {
  const {turnSignal}=loadUtility("reminder");
  const v={roomId:"r",round:1,phase:"play",mySeat:0,turn:1,tributes:[],returned:[]};
  assert.equal(turnSignal(v),"");v.turn=0;const key=turnSignal(v);assert.ok(key);
  assert.equal(turnSignal({...v,version:999,notice:"room vote"}),key);
  assert.equal(turnSignal({...v,mySeat:-1}),"");
  v.phase="tribute";v.tributes=[{from:0,submitted:false}];assert.ok(turnSignal(v));v.tributes[0].submitted=true;assert.equal(turnSignal(v),"");
  v.phase="return";v.tributes=[{to:0}];v.returned=[false];assert.ok(turnSignal(v));v.returned=[true];assert.equal(turnSignal(v),"");
});
