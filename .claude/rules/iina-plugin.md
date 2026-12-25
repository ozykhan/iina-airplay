---
paths:
  - "plugin/**"
  - "/Info.json"
---

# IINA's plugin API

Read from IINA's source (1.4.4, unless a line names another version) and proven
by the shipped plugin. Rely on these without looking them up again. Re-check one
only when a newer IINA behaves differently.

## Calls that crash IINA

Both are native crashes, so `try`/`catch` can't help.

- **`mpv.*` after `iina.window-will-close`.** Wait for the next
  `iina.file-loaded`. On quit, IINA closes every window and then destroys the mpv
  core, and any `mpv.*` call after that segfaults. The sidebar page keeps polling
  `getState` all the way through. The event also fires on a plain Cmd-W, after
  which IINA reuses the same player, plugin instance and window for the next file
  and doesn't fire `iina.window-loaded` again. A file only loads into a live mpv
  core, so `iina.file-loaded` is the safe point. Until then `main.js` answers from
  a snapshot and defers any mute restore.
- **`sidebar.*` in a `utils.exec` callback.** These callbacks run off the main
  thread, and `sidebar.show()` aborts IINA there. Keep `mpv.*` out of them too.
  Change `state` in the callback, and let the page's next `getState` poll pick it
  up. Plugin load, `iina.window-loaded`, menu callbacks and `onMessage` handlers
  do run on the main thread. `standaloneWindow.*` is safe from anywhere.

## Running binaries

- `utils.exec` runs absolute paths, and paths under `@data/` and `@tmp/`. It looks
  up a name without a `/` only among IINA's own bundled binaries.
- It replaces the environment with `LC_ALL` alone, so `PATH` is empty in whatever
  you start. Call every binary by absolute path (`/usr/bin/curl`), including from
  a script you start. The symptom of getting it wrong is "command not found" for a
  binary that is obviously installed.
- It needs the `file-system` permission in `Info.json`. IINA runs `chmod 755` on
  anything it starts from the plugin's own data directory.
- IINA isn't sandboxed, so a process you start can bind a port and use the LAN.
- `main.js` finds its own `bin/` through the identifier in its `@data` path. The
  `make dev` build has a different identifier, so don't hardcode one.
  `packaging/dev-manifest.mjs` says why it needs its own.

## Web views

- The sidebar tab and `standaloneWindow` are `WKWebView`s with the default
  configuration, which allows AirPlay. IINA's `Info.plist` sets
  `NSAllowsArbitraryLoadsInWebContent`, so plain HTTP loads in them.
- `loadFile(path)` is relative to the plugin root and clears the message
  listeners, so register `onMessage` handlers after it. In the page, the bridge is
  `iina.postMessage(name, data)` and `iina.onMessage(name, cb)`.
- `webkitShowPlaybackTargetPicker()` needs a user gesture inside web content, so a
  native menu item can't open the AirPlay picker.
- The first load of a stream can fail with `error code=4` and play on the next
  try. `sidebar.html` retries once.
- `fetch()` in the page can't reach the stream (CORS, from a `file://` origin).
  `<video>` can. To probe the stream, use `utils.exec` from `main.js`.

## What a plugin can use

JavaScript in a `JSContext`: no native code and no access to the render pipeline.
The modules are `core`, `mpv`, `event`, `menu`, `overlay`, `sidebar`,
`standaloneWindow`, `playlist`, `input`, `http` (client only), `ws` (a WebSocket
server, not HTTP), `file`, `utils` and `preferences`.

## Logs

`console.log` in `main.js` goes to IINA's own log. IINA's plugin settings have no
console. The log is off until Settings → Advanced has both **Enable advanced
settings** and **Enable logging to file** on, and IINA reads those only at launch,
so restart it. Then open **Window → Log Viewer** (⌃⌘L) and pick the subsystem
`player<N> - AirPlay`, or `- AirPlay (dev)` for the dev build. The files are in
`~/Library/Logs/com.colliderli.iina/`. For the page's own console, attach Safari's
Web Inspector (macOS 13.3 or later).
