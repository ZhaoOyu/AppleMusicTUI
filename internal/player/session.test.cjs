'use strict';

// Run the exact session injected by the browser engine without a real account.
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');
const assert = require('node:assert/strict');
const test = require('node:test');
const source = fs.readFileSync(path.join(__dirname, 'session.js'), 'utf8');
const settle = () => new Promise(resolve => setImmediate(resolve));

function fixture() {
  let now = 1000, serial = 0;
  const timers = new Map();
  const mk = {
    queue: {length: 3, position: 0}, currentPlaybackTime: 0, isPlaying: false,
    currentPlaybackDuration: 180, volume: 0.7,
    async setQueue() {}, async playLater() {},
    async play() { this.isPlaying = true; },
    async pause() { this.isPlaying = false; },
    async seekToTime(t) { this.currentPlaybackTime = t; },
    async skipToPreviousItem() { this.queue.position--; },
    async skipToNextItem() { this.queue.position++; },
  };
  const window = {MusicKit: {getInstance: () => mk}};
  const create = vm.runInNewContext(source, {
    window, Date: {now: () => now},
    setTimeout(fn, ms) { timers.set(++serial, {fn, due: now + ms}); return serial; },
    clearTimeout(handle) { timers.delete(handle); },
  });
  async function advance(ms) {
    now += ms;
    for (const [id, job] of timers) {
      if (job.due <= now) {
        timers.delete(id);
        await job.fn();
      }
    }
    await settle();
  }
  function start(n = 3, play = true) {
    create(Array.from({length: n}, (_, i) => String(i)), play);
    return window.__am;
  }
  return {mk, start, advance};
}

test('a short queue needs two advancing, active playback samples', async () => {
  const {mk, start} = fixture();
  const session = start(100);
  await settle();
  for (const t of [10, 10, 2, 2.01]) {
    mk.currentPlaybackTime = t;
    assert.equal(session.poll().ready, false);
  }
  mk.currentPlaybackTime = 2.4;
  assert.equal(session.poll().ready, true);
  assert.equal(mk.queue.length, 3);
  mk.isPlaying = false;
  mk.currentPlaybackTime = 3;
  assert.equal(session.poll().ready, false);
  mk.queue.length = 0;
  mk.isPlaying = true;
  for (const t of [4, 5]) {
    mk.currentPlaybackTime = t;
    assert.equal(session.poll().ready, false);
  }
});

test('an append must grow the actual browser queue even after a partial load', async () => {
  const {mk, start} = fixture();
  const session = start(100);
  await settle();
  session.append(['a']);
  await settle();
  for (const t of [0, 1]) {
    mk.currentPlaybackTime = t;
    assert.equal(session.poll().ready, false);
  }
  mk.queue.length = 4;
  assert.equal(session.poll().ready, true);
});

test('queue rejection is reported and stale completion cannot start a replacement', async () => {
  const {mk, start} = fixture();
  let finish;
  mk.setQueue = () => new Promise(resolve => { finish = resolve; });
  const old = start();
  assert.equal(old.poll().ready, false);
  mk.setQueue = async () => { throw Error('unavailable'); };
  const next = start();
  finish();
  await settle();
  assert.equal(next.poll().error, 'unavailable');
  assert.equal(next.poll().ready, false);
  assert.equal(mk.isPlaying, false);
});

test('p rewinds item zero, ignores repeated presses and recovers from rejected skips', async () => {
  const {mk, start, advance} = fixture();
  const session = start();
  await settle();
  mk.currentPlaybackTime = 52;
  await session.skip(true);
  assert.equal(mk.currentPlaybackTime, 0);
  assert.equal(mk.queue.position, 0);
  await advance(400);
  mk.queue.position = 2;
  await Promise.all(Array.from({length: 60}, () => session.skip(true)));
  assert.equal(mk.queue.position, 1);
  await advance(400);
  mk.skipToPreviousItem = async () => { throw Error('busy'); };
  await assert.rejects(session.skip(true), /busy/);
  await advance(400);
  await session.skip(false);
  assert.equal(mk.queue.position, 2);
});

test('a transient end-of-track state is guarded only during a skip', async () => {
  const {mk, start, advance} = fixture();
  const session = start();
  await settle();
  session.status();
  await session.skip(false);
  mk.isPlaying = false;
  mk.currentPlaybackTime = 179.8;
  assert.equal(session.status().switching, true);
  Object.defineProperty(mk, 'currentPlaybackDuration', {get() {throw Error('swapping');}});
  assert.equal(session.status().switching, true);
  await advance(5100);
  assert.throws(() => session.status(), /swapping/);
});

test('terminal loss pauses playback and older timers leave a replacement alone', async () => {
  const {mk, start, advance} = fixture();
  const a = start();
  await settle();
  await a.close();
  assert.equal(mk.isPlaying, false);
  const b = start();
  await settle();
  b.status();
  await advance(11000);
  assert.equal(mk.isPlaying, true);
  b.status();
  await advance(11900);
  assert.equal(mk.isPlaying, true);
  await advance(110);
  assert.equal(mk.isPlaying, false);
});

test('a delayed skip finishing after close cannot restart sound', async () => {
  const {mk, start, advance} = fixture();
  const session = start();
  await settle();
  let finish;
  mk.skipToNextItem = () => new Promise(resolve => { finish = resolve; });
  const pending = session.skip(false);
  await session.close();
  await advance(3500);
  finish();
  await pending;
  assert.equal(mk.isPlaying, false);
});
