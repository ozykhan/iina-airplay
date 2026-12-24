import test from "node:test";
import assert from "node:assert/strict";
import { fileURLToPath } from "node:url";
import { assess, check, compareVersions, readPin, releases, report } from "../check-upstream.mjs";

const root = fileURLToPath(new URL("../..", import.meta.url));

test("versions compare by number, not by text", () => {
  assert.ok(compareVersions("1.26.12", "1.26.4") > 0);
  assert.ok(compareVersions("9.0", "9.0.1") < 0);
  assert.equal(compareVersions("9.0", "9.0.0"), 0);
});

test("releases skips candidates and development tags, and folds peeled ones", () => {
  const out = [
    "aaa\trefs/tags/go1.26.4",
    "bbb\trefs/tags/go1.26.4^{}",
    "ccc\trefs/tags/go1.28rc1",
    "ddd\trefs/tags/go1.27.0",
    "",
  ].join("\n");
  assert.deepEqual(releases(out, /refs\/tags\/go(\d+\.\d+(?:\.\d+)?)$/), ["1.26.4", "1.27.0"]);
});

test("a patch follower moves within its series and only mentions a newer one", () => {
  const r = assess({ pinned: "9.0.1", available: ["9.0", "9.0.1", "9.0.3", "9.1"], follow: "patch" });
  assert.equal(r.update, "9.0.3");
  assert.deepEqual(r.notes, ["a newer series exists (9.1)"]);
});

test("a newer series alone does not make a patch follower outdated", () => {
  const r = assess({ pinned: "9.0.3", available: ["9.0.3", "9.1"], follow: "patch" });
  assert.equal(r.update, null);
  assert.equal(r.outdated, false);
});

test("a series upstream has stopped patching is outdated even at its last patch", () => {
  const pin = { pinned: "1.26.12", follow: "patch", supportedSeries: 2 };
  assert.equal(assess({ ...pin, available: ["1.26.12", "1.27.5"] }).outdated, false);
  const r = assess({ ...pin, available: ["1.26.12", "1.27.5", "1.28.0"] });
  assert.equal(r.outdated, true);
  assert.equal(r.update, null);
  assert.match(r.notes[0], /1\.26 series no longer gets fixes/);
});

test("a latest follower takes any newer release", () => {
  assert.equal(assess({ pinned: "1.5.4", available: ["1.5.4", "1.6.0"], follow: "latest" }).update, "1.6.0");
});

// Silence must never read as "current".
test("no upstream releases, or a pin that cannot be found, is an error", () => {
  assert.throws(() => assess({ pinned: "1.0.0", available: [], follow: "latest" }), /no releases/);
  assert.throws(() => readPin("nothing here", /^X="(.*)"$/m, "X"), /cannot find the X pin/);
});

test("the real pins are readable, and the report names each one", () => {
  const tags = {
    "https://github.com/golang/go.git": "a\trefs/tags/go99.0.0",
    "https://github.com/FFmpeg/FFmpeg.git": "a\trefs/tags/n99.0",
    "https://github.com/videolan/dav1d.git": "a\trefs/tags/99.0.0",
  };
  const rows = check(root, (remote) => tags[remote]);
  assert.equal(rows.length, 3);
  for (const r of rows) assert.match(r.pinned, /^\d+\.\d+/);
  assert.equal(rows[2].update, "99.0.0");
  const text = report(rows);
  for (const r of rows) assert.ok(text.includes(`| ${r.name} | ${r.pinned} |`));
});
