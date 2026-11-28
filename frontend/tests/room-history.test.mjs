import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import vm from 'node:vm';
import ts from 'typescript';

function setup() {
  const values=new Map(),context={exports:{},URL,localStorage:{getItem:k=>values.get(k)??null,setItem:(k,v)=>values.set(k,v)}};
  vm.runInNewContext(ts.transpileModule(readFileSync(new URL('../src/services/room-history.ts',import.meta.url),'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText,context);
  return {...context.exports,values};
}
test('recent rooms work for either game and never retain credentials in URLs',()=>{
  const s=setup();s.rememberRoom('upgrade','ws://server/ws?room=S-ABCDE&name=Alice&token=secret');
  let recent=s.recentRoom();assert.equal(recent.game,'upgrade');assert.equal(recent.code,'S-ABCDE');assert.equal(recent.name,'Alice');assert.equal(new URL(recent.url).searchParams.has('token'),false);
  s.rememberRoom('guandan','ws://server/ws/guandan?room=G-ABCDE&name=Bob');recent=s.recentRoom();assert.equal(recent.game,'guandan');assert.equal(recent.name,'Bob');
});
test('legacy guandan history is retained and corrupt history does not break the lobby',()=>{
  const s=setup();s.values.set('guandan-last-url','ws://server/ws/guandan?room=old');assert.equal(s.recentRoom().code,'old');
  s.values.set('poker-last-room','broken');assert.equal(s.recentRoom(),null);
  s.values.set('poker-last-room',JSON.stringify({game:'guandan',url:'https://other/'}));assert.equal(s.recentRoom(),null);
});
