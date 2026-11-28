import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { webcrypto } from "node:crypto";
import vm from "node:vm";
import ts from "typescript";

function setup() {
  const calls=[],storage=new Map(),connections=[],location={hash:"#/",href:"http://localhost/?room=old#/"},reply={exists:true};
  const context={exports:{},URL,crypto:webcrypto,AbortSignal,location,history:{state:null,replaceState:(_s,_t,url)=>location.href=url},
    require:()=>({useGameStore:()=>({connect:url=>connections.push(url)})}),
    sessionStorage:{getItem:k=>storage.get(k)??null,setItem:(k,v)=>storage.set(k,v),removeItem:k=>storage.delete(k)},
    fetch:async url=>{calls.push(String(url));return {ok:true,json:async()=>({game:new URL(url).searchParams.get('room')?.startsWith('S-') ? 'upgrade':'guandan',...reply})};},
  };
  vm.runInNewContext(ts.transpileModule(readFileSync(new URL('../src/services/room-entry.ts',import.meta.url),'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText,context);
  return {...context.exports,calls,storage,connections,location,reply};
}
test("joining checks the room exists and identifies its game without asking the joiner",async()=>{
  const s=setup();const g=s.roomCode("guandan"),u=s.roomCode("upgrade");
  assert.match(g,/^G-[A-Z0-9]{5}$/);assert.match(u,/^S-[A-Z0-9]{5}$/);
  assert.equal(await s.resolveGame(g,'ws://server/ws'),"guandan");assert.equal(await s.resolveGame(u,'ws://server/ws'),"upgrade");assert.equal(s.calls.length,2);
});

test("a new room code enters the default lobby without a separate create action",async()=>{
  const s=setup();s.reply.exists=false;
  assert.equal(await s.resolveGame('G-WRONG','ws://server/ws'),'upgrade');
  assert.equal(s.connections.length,0);assert.equal(s.storage.size,0);
});
test("invitation links carry only a room code, and typed codes tolerate lower case",()=>{
  const s=setup();const link=new URL(s.invitationUrl('http://server/?token=secret&name=Alice#/guandan','G-ABCDE'));
  assert.equal(link.search,'?room=G-ABCDE');assert.equal(link.hash,'#/');
  assert.equal(s.normalizeRoomCode(' g-abcde '),'G-ABCDE');assert.equal(s.normalizeRoomCode(' OldRoom '),'OldRoom');
});
test("legacy room discovery uses the configured server without joining or passing credentials",async()=>{
  const s=setup();assert.equal(await s.resolveGame('old-room','wss://remote/prefix/ws/guandan?token=secret&name=me'),"guandan");
  const url=new URL(s.calls[0]);assert.equal(url.origin,'https://remote');assert.equal(url.pathname,'/prefix/api/rooms/type');assert.equal(url.search,'?room=old-room');
});
test("room entry builds the right socket and leaves the other game's active session",()=>{
  const s=setup();const url=s.socketAddress('wss://server/ws/guandan?token=private&room=G-ABCDE','guandan');assert.equal(url.pathname,'/ws/guandan');assert.equal(url.searchParams.has('token'),false);
  assert.equal(s.socketAddress(url.toString(),'upgrade').pathname,'/ws');
  s.enterRoom({game:'guandan',url:url.toString()});assert.equal(s.storage.get('guandan-url'),url.toString());assert.equal(s.location.hash,'/guandan');assert.equal(s.connections.length,0);
  assert.equal(new URL(s.location.href).searchParams.has('room'),false);
  s.enterRoom({game:'upgrade',url:'wss://server/ws?room=S-ABCDE'});assert.equal(s.storage.has('guandan-url'),false);assert.equal(s.location.hash,'/');assert.equal(s.connections.length,1);
});
