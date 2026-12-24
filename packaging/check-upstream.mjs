#!/usr/bin/env node
// Compares the versions this repository pins and ships with what upstream has
// released: the Go that builds airplay-helper, and the FFmpeg and dav1d inside
// bin/ffmpeg.
//
//     node packaging/check-upstream.mjs
//
// Prints a markdown report. Exits 0 when every pin is current and 10 when one
// is not. Anything else means it could not tell, and 1 is what node exits with
// on a crash, so "outdated" gets a code of its own.
//
// Pinning is what makes the package reproducible, and also what lets a pin go
// stale without anyone noticing: v0.4.3 shipped a helper built with Go 1.26.4,
// eight releases behind, missing a fix for a denial of service in the file
// server it runs on the LAN. .github/workflows/upstream-versions.yml runs this
// every week and files an issue.
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

export const OUTDATED = 10;

const numbers = (v) => v.split(".").map(Number);

export function compareVersions(a, b) {
  const x = numbers(a), y = numbers(b);
  for (let i = 0; i < Math.max(x.length, y.length); i++) {
    const d = (x[i] || 0) - (y[i] || 0);
    if (d !== 0) return d;
  }
  return 0;
}

const newest = (versions) => [...versions].sort(compareVersions).pop();
const series = (v) => numbers(v).slice(0, 2).join(".");

// Reads one pin out of a file's text. Throws rather than returning nothing: a
// pin that has moved or been renamed must not read as "nothing to update".
export function readPin(text, pattern, what) {
  const m = pattern.exec(text);
  if (!m) throw new Error(`cannot find the ${what} pin`);
  return m[1];
}

// Release versions from `git ls-remote --tags` output. pattern captures the
// version and must reject release candidates and development tags.
export function releases(lsRemote, pattern) {
  const found = new Set();
  for (const line of lsRemote.split("\n")) {
    const m = pattern.exec(line.replace(/\^\{\}$/, "").trim());
    if (m) found.add(m[1]);
  }
  return [...found];
}

// What to say about one pin: the version to move to, or null when current.
// - "patch" follows the pinned major.minor, where fixes land without changes
//   in behaviour. A newer series is mentioned, not asked for.
// - "latest" follows every release.
// supportedSeries is how many series upstream patches at a time, if it says.
export function assess({ pinned, available, follow, supportedSeries }) {
  if (available.length === 0) throw new Error("upstream lists no releases");
  const top = newest(available);
  const target = follow === "latest" ? top
    : newest(available.filter((v) => series(v) === series(pinned))) || pinned;
  const newer = [...new Set(available.map(series))]
    .filter((s) => compareVersions(s, series(pinned)) > 0);
  const notes = [];
  const unsupported = supportedSeries !== undefined && newer.length >= supportedSeries;
  if (unsupported) {
    notes.push(`the ${series(pinned)} series no longer gets fixes; the newest release is ${top}`);
  } else if (follow === "patch" && newer.length > 0) {
    notes.push(`a newer series exists (${top})`);
  }
  const update = compareVersions(target, pinned) > 0 ? target : null;
  return { update, outdated: update !== null || unsupported, notes };
}

const PINS = [
  {
    name: "Go (builds airplay-helper)",
    file: "helper/go.mod",
    pin: /^go (\d+\.\d+\.\d+)$/m,
    remote: "https://github.com/golang/go.git",
    tag: /refs\/tags\/go(\d+\.\d+(?:\.\d+)?)$/,
    follow: "patch",
    supportedSeries: 2, // go.dev/doc/devel/release: until there are two newer major releases
    note: "Go 1.27 and later need macOS 13, and the README promises macOS 12",
  },
  {
    name: "FFmpeg",
    file: "packaging/build-ffmpeg.sh",
    pin: /^FFMPEG_VERSION="(\d+(?:\.\d+)+)"$/m,
    remote: "https://github.com/FFmpeg/FFmpeg.git",
    tag: /refs\/tags\/n(\d+\.\d+(?:\.\d+)?)$/,
    follow: "patch",
    note: "change FFMPEG_SHA256 with it",
  },
  {
    name: "dav1d",
    file: "packaging/build-ffmpeg.sh",
    pin: /^DAV1D_VERSION="(\d+(?:\.\d+)+)"$/m,
    remote: "https://github.com/videolan/dav1d.git", // the official mirror
    tag: /refs\/tags\/(\d+\.\d+\.\d+)$/,
    follow: "latest",
    note: "change DAV1D_COMMIT with it",
  },
];

export function report(rows) {
  const lines = [
    "| Component | Pinned | Update to | Pinned in | Notes |",
    "| --- | --- | --- | --- | --- |",
  ];
  for (const r of rows) {
    lines.push(`| ${r.name} | ${r.pinned} | ${r.update || (r.outdated ? "see notes" : "current")} | \`${r.file}\` | ${r.notes.join("; ")} |`);
  }
  return lines.join("\n") + "\n";
}

export function check(root, lsRemote) {
  return PINS.map((p) => {
    const pinned = readPin(readFileSync(join(root, p.file), "utf8"), p.pin, p.name);
    const result = assess({ ...p, pinned, available: releases(lsRemote(p.remote), p.tag) });
    const notes = result.outdated ? [...result.notes, p.note] : result.notes;
    return { name: p.name, file: p.file, pinned, ...result, notes };
  });
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const root = join(dirname(fileURLToPath(import.meta.url)), "..");
  const rows = check(root, (remote) =>
    execFileSync("git", ["ls-remote", "--tags", remote], { encoding: "utf8", maxBuffer: 64 * 1024 * 1024 }));
  process.stdout.write(report(rows));
  process.exitCode = rows.some((r) => r.outdated) ? OUTDATED : 0;
}
