// Chrome serializes this function into the selected tab's isolated world.
async function player(action) {
  if (location.origin !== 'https://open.spotify.com') return {error: 'tab'};
  const get = name => document.querySelector(`[data-testid="${name}"]`);
  const slider = () => get('playback-progressbar')?.querySelector('input[type="range"]');
  const disabled = el => !el || el.disabled || el.getAttribute('aria-disabled') === 'true';
  const unavailable = {error: 'unavailable'};
  if (action) {
    if (['back', 'forward', 'restart'].includes(action)) {
      const bar = slider();
      if (disabled(bar) || !(Number(bar.max) > 0)) return unavailable;
      const ms = action === 'restart' ? 0 : bar.valueAsNumber + (action === 'back' ? -5000 : 5000);
      bar.valueAsNumber = Math.min(Number(bar.max), Math.max(0, ms));
      bar.dispatchEvent(new Event('input', {bubbles: true}));
      bar.dispatchEvent(new Event('change', {bubbles: true}));
    } else {
      const controls = {toggle: 'playpause', previous: 'skip-back', next: 'skip-forward'};
      if (!Object.hasOwn(controls, action)) return unavailable;
      const button = get('control-button-' + controls[action]);
      if (disabled(button)) return unavailable;
      button.click();
    }
    await new Promise(resolve => setTimeout(resolve, 120));
  }
  const media = navigator.mediaSession?.metadata;
  const titleNode = get('context-item-info-title') || get('nowplaying-track-link');
  const widget = get('now-playing-widget') || get('now-playing-bar');
  const links = [titleNode?.closest('a'), titleNode?.querySelector('a'),
    widget?.querySelector('a[href*="/track/"]'), widget?.querySelector('a[href*="highlight="]')];
  let id, trackLink;
  for (const link of links) {
    if (!link || link.origin !== location.origin) continue;
    const highlight = new URLSearchParams(link.search).get('highlight');
    id = link.pathname.match(/\/track\/([a-zA-Z0-9]{22})\/?$/)?.[1]
      || highlight?.match(/^spotify:track:([a-zA-Z0-9]{22})$/)?.[1];
    if (id) {
      trackLink = link;
      break;
    }
  }
  const title = titleNode?.textContent.trim() || trackLink?.textContent.trim() || media?.title;
  const artists = Array.from((widget || document).querySelectorAll('[data-testid="context-item-info-artist"]'), a => a.textContent.trim());
  const readTime = name => {
    const text = get(name)?.textContent.trim();
    if (!/^(?:\d+:)?\d+:[0-5]\d$/.test(text)) return undefined;
    return text.split(':').reduce((s, n) => 60 * s + Number(n), 0) * 1000;
  };
  const bar = slider();
  const duration = readTime('playback-duration');
  const max = Number(bar?.max);
  const hasMillis = max > 0 && (duration == null || Math.abs(max - duration) < 2000);
  const durationMS = hasMillis ? Math.round(max) : duration;
  const positionMS = hasMillis ? Math.round(bar.valueAsNumber) : readTime('playback-position');
  if (!title && !id) return {error: durationMS ? 'metadata' : 'idle'};
  const toggle = get('control-button-playpause');
  const icon = toggle?.querySelector('svg')?.getAttribute('data-encore-id');
  const state = navigator.mediaSession?.playbackState;
  const playing = icon === 'iconPause' || icon === 'iconPlay' ? icon === 'iconPause'
    : state === 'playing' || state === 'paused' ? state === 'playing'
    : /^(pause|jeda)/i.test(toggle?.getAttribute('aria-label'));
  return {
    id: id ? 'spotify:track:' + id : '',
    title: (title || id).slice(0, 512),
    artist: (artists.join(', ') || media?.artist || '').slice(0, 512),
    durationMS: positionMS == null ? 0 : durationMS, positionMS, playing
  };
}

let connection;
chrome.action.onClicked.addListener(tab => {
  const tabId = tab.id;
  let lastBadge, port, retry;
  let failures = 0;
  function badge(text) {
    if (text === lastBadge) return;
    lastBadge = text;
    chrome.action.setBadgeText({tabId, text});
  }
  if (!tab.url?.startsWith('https://open.spotify.com/')) return badge('WEB');
  connection?.close();
  function close(text = '') {
    if (connection?.close !== close) return;
    connection = undefined;
    clearTimeout(retry);
    port?.disconnect();
    port = undefined;
    badge(text);
  }
  function connect() {
    const current = chrome.runtime.connectNative('local.spoticow');
    port = current;
    current.onDisconnect.addListener(() => {
      const failed = chrome.runtime.lastError;
      if (port !== current) return;
      port = undefined;
      if (failures >= 3) return close(failed ? 'ERR' : '');
      badge('ERR');
      retry = setTimeout(connect, 1000 * 2 ** failures++);
    });
    current.onMessage.addListener(async action => {
      if (port !== current) return;
      try {
        const [frame] = await chrome.scripting.executeScript({target: {tabId}, func: player, args: [action]});
        if (port !== current) return;
        if (!frame?.result || frame.result.error === 'tab') return close();
        current.postMessage(frame.result);
        failures = 0;
        badge('ON');
      } catch {
        if (port === current) close('ERR');
      }
    });
  }
  connection = {close, tabId};
  connect();
});
chrome.tabs.onRemoved.addListener(id => {
  if (connection?.tabId === id) connection.close();
});
