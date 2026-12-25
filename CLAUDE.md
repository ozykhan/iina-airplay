# IINA AirPlay plugin

An IINA plugin that gets the file IINA is playing onto an Apple TV. It has
shipped: people install and update it through IINA.

It does a handoff, not a mirror. IINA renders through mpv, and macOS sends
AirPlay video only through AVFoundation, so a plugin can't send IINA's own
output. Instead the plugin (`plugin/`) starts a Go helper (`helper/`), which
packages the file with a bundled `ffmpeg` and serves it on the LAN. The Apple TV
pulls that stream, and IINA stays the remote control.

This design is settled and was proven on a real TV. No native code inside IINA,
and no window besides the sidebar tab. Read `docs/feasibility.md` before
proposing a change to it. `prototype/` is the record of the tests that settled
it, not code to build on.

## Check your work

```sh
make test                                     # everything; CI runs exactly this, on macOS
cd helper && go test -run TestWatchParent .   # one Go test
node --test plugin/tests/main.test.mjs        # one plugin test file
./packaging/tests/pack-paths.test.sh          # one packaging test
```

- The real-media tests in `helper/e2e_test.go` skip themselves when there is no
  system `ffmpeg`, and the suite still passes. After a change to the transcode
  path, run them with `-v` and check that they ran.
- On Linux, cloud sessions included, `make test` can't pass, and it stops at the
  Go suite. Run the plugin and packaging tests by themselves. These fail there
  without a bug: `TestInitSegmentCodecsMatchFfmpegOwn` (with Ubuntu's ffmpeg
  6.1), `verify.test.sh` and `release-notes.test.sh` (they need macOS tools).
- A cast to a real Apple TV needs the hardware. If nobody has tested one, say so
  in the pull request.

To try a change in IINA on a Mac, run `make dev` and restart IINA. It loads as
"AirPlay (dev)", next to an installed copy. `make undev` takes it out again.
`CONTRIBUTING.md` lists what to install first.

## Branches and releases

- Branch off `master` and open pull requests into it. They are squash-merged, so
  the title (`feat:`, `fix:`, `docs:`, …) and body become the commit.
- `main` is a mirror of `master`, kept by `.github/workflows/mirror-main.yml`.
  Never commit to `main`, open a pull request into it, or rename either branch:
  IINA 1.4 checks for updates on `master`, and IINA 1.5 on `main`.
- The root `Info.json` is the update feed as well as the manifest. IINA reads
  `ghVersion` from the branch, not from the release, so merging a higher number
  offers the update to every install at once. Change `version` and `ghVersion`
  only in a release pull request, which is merged after the release is
  published.
- `make dev` generates `plugin/Info.json`, which is gitignored and never ships.
  Edit the root one.
- For a release, or when IINA says "No update found." or "Error checking for
  updates.", use the `cutting-a-release` skill. The reasoning is in
  `docs/releasing.md`.

## Formats

- Remux rather than re-encode whenever the Apple TV can play the streams as they
  are. Remuxing an HEVC film takes seconds, and nobody will wait for a UHD
  re-encode.
- Apple TV 4K accepts H.264 and HEVC (Main, Main 10) in MP4, M4V, MOV and HLS,
  with Dolby Vision Profile 5, HDR10, HDR10+ and HLG, and AAC, AC-3, E-AC-3,
  Atmos, ALAC and FLAC audio. It doesn't accept MKV, DTS, DTS-HD, TrueHD or PGS
  subtitles.
- Text subtitles convert to WebVTT. Burning in PGS would re-encode the whole
  video.

## Facts about one part of the code

These load when you open a file they cover. Read them yourself when you plan
work there without opening one.

- `.claude/rules/iina-plugin.md`, for `plugin/`: IINA's plugin API, the calls
  that crash IINA, and where the logs are.
- `.claude/rules/helper.md`, for `helper/` and the ffmpeg build: serving to the
  TV, HDR playlists and AV1.
