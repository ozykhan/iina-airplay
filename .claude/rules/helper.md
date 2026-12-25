---
paths:
  - "helper/**"
  - "packaging/build-ffmpeg.sh"
---

# The helper and the stream

## Serving

- The Apple TV pulls the stream itself. Bind `0.0.0.0` and advertise the Mac's LAN
  address, because `127.0.0.1` can't work.
- No Local Network permission is needed. The helper only accepts inbound TCP, and
  AirPlay goes through WebKit; macOS gates neither (Apple TN3179). IINA never
  prompts and never appears in that list.
- IINA doesn't stop a process it started, whether it quits or crashes. The helper
  exits by itself once IINA's pid is gone (`watchdog.go`), and a new one takes over
  from any left running (`pidfile.go`).

## HDR and the master playlist

Only subtitled casts are handed `master.m3u8`; the others get `index.m3u8`.
ffmpeg's master isn't enough for HDR: hlsenc writes `CODECS` only for H.264, and
never `VIDEO-RANGE` or `FRAME-RATE`. AVFoundation then rejects the stream:

- Error -12927 for an HDR10 stream whose variant has no `VIDEO-RANGE`, because
  that declares it SDR.
- Error -12642, `HDR alternate is missing FRAME-RATE`, for an HDR variant without
  one.

So the helper adds what is missing when it serves the master (`mp4info.go`,
`playlist.go`): `CODECS` always, and the other two for HDR. It reads them from
`init.mp4` and the first segment. ffmpeg writes a `colr` box into `init.mp4` only
when the source container tags the transfer, so the plugin also passes mpv's
`video-params/gamma` as a fallback (`-vrange`).

This was verified on macOS AVFoundation, which also plays HLG in an SDR variant.
tvOS itself is untested. CoreMedia logs why it rejects a master: see "What you
cannot test without hardware" in `CONTRIBUTING.md`.

## ffmpeg

- IINA bundles the `libav*` dylibs but no `ffmpeg` command, so the plugin ships its
  own build (`packaging/build-ffmpeg.sh`).
- ffmpeg's native `av1` decoder works only with AV1 decode hardware. Without it,
  every frame fails ("Your platform doesn't support hardware accelerated AV1
  decoding"), although `ffmpeg -decoders` lists it in every build. `job.go` names
  `libdav1d` for AV1 sources, and the build links it statically.
