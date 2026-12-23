// One playback session per warm page. Late callbacks must never confirm or
// stop a replacement queue, even when the old terminal exited unexpectedly.
((songs, autoplay) => {
  const mk = window.MusicKit.getInstance();
  const current = () => window.__am === session;
  const size = () => mk.queue?.length ?? mk.queue?.items?.length ?? 0;
  const session = window.__am = {};
  let pending, previousTime, timer, busyUntil = 0, switchingUntil = 0, stopped = false;

  async function stop() {
    if (!current()) return;
    stopped = true;
    clearTimeout(timer);
    try { await mk.pause(); } catch { /* a page can be mid-transition */ }
  }
  function heartbeat(timeout) {
    clearTimeout(timer);
    if (!stopped && current()) timer = setTimeout(stop, timeout);
  }
  session.close = () => {
    // A slow skip or play can start sound again after pause resolves.
    setTimeout(stop, 500);
    setTimeout(stop, 3000);
    return stop();
  };
  session.play = async (target) => {
    for (let n = 0; n < 300 && Math.max(mk.queue?.position || 0, 0) < target; n++) {
      if (stopped || !current()) return false;
      await mk.skipToNextItem();
      await new Promise(resolve => setTimeout(resolve, 50));
    }
    if (stopped || !current()) return false;
    await mk.play();
    if (stopped) await stop();
    return true;
  };

  // Some songs cannot be resolved in a storefront. A short initial queue is
  // usable only after setQueue resolved and two playing samples advanced.
  // Appends always need actual growth, measured against the browser queue.
  session.poll = () => {
    const length = size();
    const active = pending.initial && pending.ok && mk.isPlaying &&
      (length > 0 || mk.nowPlayingItem);
    const time = active ? mk.currentPlaybackTime : undefined;
    const advanced = Number.isFinite(time) && time > 0 && time > previousTime + 0.05;
    previousTime = time;
    return {ready: !!pending.ok && (length >= pending.goal || advanced),
            error: pending.error || ''};
  };
  session.append = (ids) => {
    const request = pending = {goal: size() + ids.length};
    const add = typeof mk.playLater === 'function' ?
      mk.playLater({songs: ids}) : mk.queue.append({songs: ids});
    Promise.resolve(add).then(() => { request.ok = true; })
      .catch(err => { request.error = String(err?.message || err || 'append failed'); });
    return true;
  };

  session.skip = async (back) => {
    const now = Date.now();
    if (stopped || !current() || now < busyUntil) return false;
    switchingUntil = busyUntil = now + 5000;
    try {
      if (!back) await mk.skipToNextItem();
      else if (mk.queue?.position > 0) await mk.skipToPreviousItem();
      else if (mk.queue?.position === 0) await mk.seekToTime(0);
      return true;
    } finally {
      if (stopped) await stop();
      if (busyUntil === now + 5000) busyUntil = Date.now() + 320;
    }
  };
  let lastStatus;
  session.status = () => {
    heartbeat(12000);
    const switching = Date.now() < switchingUntil;
    try {
      const index = mk.queue?.position;
      lastStatus = {
        index: Number.isInteger(index) ? index : 0,
        position: mk.currentPlaybackTime || 0,
        duration: mk.currentPlaybackDuration || 0,
        playing: !!mk.isPlaying,
        volume: Math.round((mk.volume ?? 1) * 100),
        switching,
      };
      return lastStatus;
    } catch (err) {
      if (!switching || !lastStatus) throw err;
      return {...lastStatus, switching: true};
    }
  };

  // Leave enough time for the initial queue handshake (45 seconds).
  heartbeat(60000);
  const request = pending = {initial: true, goal: songs.length};
  mk.setQueue({songs}).then(() => {
    if (!current() || stopped) return;
    request.ok = true;
    if (autoplay) return session.play(0);
  }).catch(err => { request.error = String(err?.message || err || 'setQueue failed'); });
  return true;
})
