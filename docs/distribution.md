# Distribution design — how strangers install this

> Decided 2026-08-29, after the Gatekeeper experiment below. Baseline for the real
> plugin: **one `.iinaplgz` bundling the JS plugin, a small Go supervisor binary,
> and a pinned static LGPL ffmpeg. No first-run downloads, no native code loaded
> into IINA, no Apple Developer ID.**

> **Status 2026-08-30:** `make pack` builds the package locally and
> `packaging/verify.sh` gates it. **A packed `.iinaplgz` has been installed
> through IINA and cast to a real Apple TV** (2026-08-29), confirming the
> Gatekeeper finding below in practice. CI now builds, verifies and remux-tests
> the package on both architectures on every PR and tag push, and attaches it
> to a draft GitHub release. **The x86_64 slice has now executed on genuine
> Intel hardware for the first time** — previously it was only checked
> structurally and under Rosetta — with `verify.sh`'s licensing and encoder
> assertions and a real `test-package.sh` remux both passing natively on
> Intel. **And `v0.1.0` has been installed from the published GitHub release
> through IINA's own repo-slug installer and cast to a real Apple TV**, with
> no `com.apple.quarantine` anywhere in the installed tree — only
> `com.apple.provenance`, which does not trigger Gatekeeper. The installed
> binaries' SHA-256 sums match the released asset's recorded hashes exactly
> and `bin/VERSIONS` reports `helper_version=v0.1.0`, so these are the CI-built
> bits that came down the release channel, not a leftover local install. Both
> questions this round opened are now closed. See
> `docs/superpowers/specs/2026-08-30-ci-release-design.md` and
> `docs/releasing.md`.

> **Status 2026-08-31:** `v0.2.0` shipped through this same chain and found the
> one gap it never covered — the **update** path. Installing and updating read
> different URLs, and `Info.json` was not where the update check looks
> (`raw.githubusercontent.com/<ghRepo>/master/Info.json`, the repository root of
> `master`), so a release that passed every gate reached nobody. The manifest now
> lives at the repo root and `packaging/pack.sh` copies it in;
> `packaging/check-published.sh` gates both mechanisms after publish. Full
> account in `docs/releasing.md`.

> **Status 2026-10-04:** IINA 1.5.0 shipped with a built-in plugin store, and
> this plugin is in it — listed under Community Plugins in `iina/iina`'s
> `plugins.json`. The same release moved the update beacon from `master` to
> `main`, where this repository had nothing, and turned the miss into a visible
> error for every plugin the user has. `main` now mirrors `master`
> (`.github/workflows/mirror-main.yml`) and `check-published.sh` reads both.
> Full account in `docs/releasing.md`, "Two branches, because two IINAs".

## The decision, and the two designs it beat

The plugin needs three things on a stranger's Mac: an ffmpeg-class remuxer, a LAN
HTTP server, and helper lifecycle management. Neither `python3` nor `ffmpeg` can be
assumed to exist (python3 ships with Xcode CLT, not macOS). Three candidates:

1. **Tiny bundled helper + first-run download of ffmpeg.** Dies on the download:
   it re-introduces a hidden prerequisite (GitHub reachable at first cast — a real
   problem for IINA's large Chinese user base, corporate TLS-inspection networks,
   and offline Macs), adds a permanent supply-chain surface (the release asset URL
   must resolve forever; re-tagging a release bricks fresh installs), and needs
   version-skew handling between plugin and cached binaries. Meanwhile it still
   requires maintaining a pinned ffmpeg build in CI — the cost it was supposed to
   avoid.
2. **One all-in-one binary linking libav.** Dies on the linking: stream-copy remux
   via the API is easy, but our pipeline already includes an audio transcode
   (lossless → E-AC-3), which means reimplementing ffmpeg's transcode loop and its
   twenty years of PTS/sync edge cases; the subtitle roadmap (WebVTT conversion,
   PGS burn-in via libavfilter graphs) multiplies that. It also puts a static-libav
   + CGo cross-compile in the contribution critical path.
3. **Bundle both: supervisor + pinned static ffmpeg CLI in the package.** What
   remains when 1 and 2 lose their signature features. Fully offline after install,
   media edge cases stay ffmpeg's problem, contributors build JS+Go trivially while
   CI owns the ffmpeg build. Cost: a 24.7 MB package (measured: 24,674,608 bytes,
   containing ffmpeg 9.0.1 universal at 43.3 MB and the helper universal at
   12.2 MB before zip compression) — a one-time download through IINA's
   installer, where a big file is least painful. **Chosen.**

## Gatekeeper: verified, not assumed (2026-08-29)

The design only works if binaries inside an IINA-installed package run without
notarization. Verified two ways:

- **Source:** IINA's installer downloads release assets via `Just.get` +
  `Data.write(to:)` and source zips via `curl -fsSL`, then extracts with
  `/bin/sh -c "unzip …"` (`JavascriptPlugin.create(fromPackageURL:)`). None of
  these apply `com.apple.quarantine`, and IINA's Info.plist has no
  `LSFileQuarantineEnabled`.
- **Experiment:** packed a `.iinaplgz` containing a compiled ad-hoc-signed binary,
  served it over HTTP, downloaded and extracted it with IINA's exact commands. The
  binary came out with only `com.apple.provenance` (does not trigger Gatekeeper)
  and executed cleanly. The counterfactual — the same binary with a browser-style
  quarantine xattr — was hard-blocked with the "Apple could not verify" dialog.

Consequences: **users must install through IINA** (browser-downloading the
`.iinaplgz` and opening it by hand puts quarantine on everything inside). Binaries
need only the ad-hoc signature the linker already adds. No $99/year, no
notarization — with the known risk that a future macOS could tighten this; if that
happens, Developer ID signing drops into the CI pipeline without design changes.

## Install channel

On IINA 1.5 and later, users pick the plugin from the built-in store: Settings →
Plugins → Get Plugins… → AirPlay, under Community Plugins. The store is IINA's
own `plugins.json`, and its Install button resolves to the same call as the
older route, which is all IINA 1.4 has: typing the GitHub repo slug
(`ozykhan/iina-airplay`) into Settings → Plugins → Install.

Either way, IINA queries the repo's **latest GitHub release** for an `.iinaplgz`
asset and installs it (falling back to `archive/main.zip` of the source if none
— so every release must carry the asset, or users get an uninstallable source
tree). That fallback used to 404 here; now that `main` exists it downloads the
source, and IINA — 1.4.4 and 1.5.0 alike — then refuses to load it, because the
entry file is under `plugin/` and not at the root. Still a failed install,
never a binary-less one.
For users who cannot reach GitHub: document IINA's "install from local package"
with the `.iinaplgz` fetched from any mirror.

## Package layout

```
iina-airplay.iinaplgz            (24.7 MB measured: 24,674,608 bytes, zipped)
├── Info.json                    sidebarTab, preferencesPage, ghRepo/ghVersion (updates)
├── main.js / sidebar.html / preferences.html   the plugin
└── bin/
    ├── airplay-helper           Go, universal, ad-hoc signed (12.2 MB)
    ├── ffmpeg                   static, universal, LGPL configure (43.3 MB)
    ├── ffmpeg-LICENSE.md        LGPL notice, repo + pinned source-tarball URL
    ├── COPYING.LGPLv2.1         the LGPL 2.1 license text itself (LGPL §1
                                  requires a copy be shipped, not just linked)
    └── VERSIONS                 helper + ffmpeg versions and SHA-256 of both,
                                  plus the SHA-256 of the ffmpeg *source* tarball
```

`utils.exec` runs binaries from absolute paths and `@data`/`@tmp`; the plugin
resolves its own install directory and calls `bin/airplay-helper` by absolute path.

## The supervisor (`airplay-helper`, Go)

Replaces `serve.sh` + python entirely. One process, stdlib only. Responsibilities:

- **Serve** the HLS output directory: correct MIME types (`.m3u8`, `.m4s`, `.mp4`)
  and Range requests (Go's `http.FileServer` provides both), bound to `0.0.0.0` on
  a **free port picked at start** (no more hardcoded 8919), LAN IP discovery.
- **Watchdog:** exit when the parent IINA process dies (poll PPID/kill-0). This
  structurally kills the orphan problem found during prototyping. On start, detect
  and kill a stale instance (pidfile and lock file in the output directory; the
  lock says who owns the directory, the pidfile whom to signal —
  `helper/pidfile.go`).
- **Run ffmpeg jobs:** spawn the bundled ffmpeg, translate its `-progress` output
  into the stdout protocol, kill on timeout or on a `stop` command.
- **Protocol:** JSON lines on stdout, consumed by the JS side through the
  `utils.exec` stdout callback — `{"event":"ready","url":…}`,
  `{"event":"progress","pct":…}`, `{"event":"error","msg":…}`. Commands arrive as
  argv (v0 needs only: source path, out dir, clip/full, stop). Remember the
  prototype lesson: the JS side must not touch `sidebar.*` from these callbacks.

Why Go: the whole server is stdlib including Range support, `GOOS/GOARCH`
cross-compilation plus `lipo` is a two-liner in CI, the artifact is a single
static binary, and `git clone && go build` works for contributors with no media
toolchain.

### LAN address selection

The TV pulls the stream, so the `ready` URL needs the Mac's reachable LAN IPv4.
Normally the helper advertises the default-route address. If it belongs to
`utun*`, it prefers the first private IPv4 on an up, non-loopback `en*`
interface. With multiple eligible interfaces, interface order decides; with
none, the VPN address remains the fallback. Without a usable default-route
address, the first up, non-loopback interface with a usable IPv4 wins.

To override the choice, enter the Mac's address on the TV's LAN in the
**LAN address** field under Settings → Plugins → AirPlay → Preferences
(`preferenceDefaults.lanIP` in `Info.json`; empty means automatic). The
plugin passes it to the helper as `serve -ip <lan-ip>` on the next cast; for
a manual helper run, append the same flag to the normal `serve` arguments.
The override rejects malformed, IPv6, loopback, link-local and unassigned
addresses, and addresses on down interfaces. It checks local assignment and
interface state, not reachability — use an interface the TV can reach. A
rejected value ends the cast with the helper's message in the sidebar. The
server still listens on `0.0.0.0`; the setting only changes the advertised
host.

## The ffmpeg build

Pinned release, custom LGPL-only configure: no GPL components (no libx264 — any
re-encode uses VideoToolbox), demuxers/decoders broad (MKV et al. must all open),
encoders limited to `aac`, `eac3`, `hevc_videotoolbox`, `h264_videotoolbox`,
`webvtt`, muxers `hls`/`mp4`/`mov`/`webvtt`/`mpegts` (`mov` and `mpegts` are
both load-bearing for the HLS path, not incidental). LGPL keeps the plugin
itself MIT-licensable;
compliance = ship the license notice and link the exact source tarball in
`bin/ffmpeg-LICENSE.md` and the release notes.

`--disable-autodetect` is required — without it, configure links whatever
Homebrew libraries happen to be present on the build machine, and the binary
only works there. Filters and decoders stay at upstream defaults (not trimmed
the way encoders/muxers are): the `-ac 6` downmix in the pipeline auto-inserts
an `aresample` filter, and the `hevc_videotoolbox` re-encode branch needs
decoders for whatever codec it's re-encoding from.

## CI / release (GitHub Actions)

`.github/workflows/ci.yml` runs `make test` on `macos-15` for every branch push
and pull request. `.github/workflows/package.yml` runs the packaging chain on
`v*` tags, on manual dispatch, and on PRs touching `packaging/`, `helper/`,
`plugin/`, `Makefile`, or `.github/workflows/package.yml` itself:

1. **`build`** (`macos-15`, arm64) gates the tag, builds the pinned ffmpeg,
   builds the universal helper, packs, then runs `verify.sh` and
   `test-package.sh`. The ffmpeg build is cached — restored before it runs,
   saved right after — on a key derived from the SHA-256 of
   `build-ffmpeg.sh`, which changes exactly when the script's own
   recipe-hash stamp would also call for a rebuild, so the two agree on when
   a rebuild is needed without ever being the same number.
2. **`verify-intel`** (`macos-15-intel`) downloads that exact artifact and runs
   the same two commands on real Intel hardware. It builds nothing, and
   installs nothing: the media its tests play is authored by `build` with
   Homebrew's ffmpeg and handed over as a second artifact
   (`IINA_AIRPLAY_FIXTURES`), because Homebrew no longer ships Intel bottles
   and compiling ffmpeg there took over an hour. It asserts
   `uname -m` is `x86_64` first: the arm64 runners have no Rosetta, so
   `verify.sh`'s x86_64 assertions *skip* there, and this job is the only
   coverage of that slice rather than redundant coverage.
3. **`release`** attaches the package and its SHA-256 to a **draft** release.
   `api.github.com/.../releases/latest` excludes drafts, so IINA cannot see it
   until a human publishes it.

**Measured on GitHub's `macos-15` runner** (two executions of the
`pull_request` run on PR #1 — the initial run and a re-run — run
33303326387): a cold cache costs about 5 minutes for the ffmpeg build
itself, about 6.5 minutes for the whole `build` job, and about 9 minutes for
`build` → `verify-intel` end to end. Warm, `build` finishes in under 2
minutes — both the GitHub cache and the script's own `.recipe-hash` stamp
agreed independently that no rebuild was needed. What the cache buys is not
mainly the minutes: it turns a rebuild that already takes single digits of
minutes into a no-op, and the restore/save split (rather than one
`actions/cache` step) means a late failure in `pack.sh`, `verify.sh`, or the
upload never discards an ffmpeg build that had already finished — a plain
`cache` step only saves if every later step in the job also succeeds. A local
`make pack` on a developer machine is considerably slower than this — see
`README.md`'s "Building the package yourself".

**`macos-15-intel` is GitHub's last x86_64 macOS image and disappears in August
2027.** After that the Intel gate has to move to self-hosted hardware or be
dropped along with the x86_64 slice.

No signing beyond ad-hoc, and no secrets of any kind.

## Failure modes

- **Helper or ffmpeg missing/not executable** (hand-copied install, quarantined by
  a browser download): detect at cast time, show one clear sidebar message naming
  the fix ("reinstall through IINA's plugin installer"). Never attempt a download.
- **Port in use / stale helper:** supervisor handles both itself (free-port pick,
  takeover of the output directory).
- **First media load flake** (see `docs/prototype.md` findings): JS retries the
  media element once before surfacing an error.

## Non-goals

Homebrew/ffmpeg detection or reuse (bundling makes it dead weight), Developer ID
signing (until macOS forces it), any runtime network access by the plugin or
helper, and Windows/Linux anything. Also: network-protocol support in the
bundled ffmpeg (it is built `--disable-network`) — network stream sources are
declined by the plugin with a clear message rather than being fetched.
