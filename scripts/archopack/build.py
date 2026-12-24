"""Build Archo's figure pack (16 §7.1 "Archo figure") from crayon-rig's baked clips.

    python scripts/archopack/build.py [--src DIR] [--out DIR] [--headpat FILE]
    python scripts/archopack/build.py --only-headpat --headpat FILE [--out DIR]
    python scripts/archopack/build.py --only-year --year DIR [--out DIR]

--src is crayon-rig's clip folder, by default
D:/Game/RimModManager_Upgrade/crayon-rig/characters/archo/build/clips-notalk, baked with

    node engine/bake/bake_clips.mjs --no-talk --top 59 --out characters/archo/build/clips-notalk characters/archo <expr...>

(crayon-rig engine/bake/README.md "Clips"): no talking mouth, since RimArcho has no chat, and
20 rows above the old top edge, which the ribbon tip used to touch. The folder holds
clips.json and _frames/<clip>/NN.png (full alpha). Every clip runs on the same 2.4 s clock of
36 phases (P = 36, K = clips.json "k", 12):

  <e>       the expression's loop, phases 0..35
  <e>-out   from <e> back to the idle, phases 0..K-1 (follows the loop's last frame)
  bridge    the idle, phases K..35-K (between an out and the next in)
  <e>-in    from the idle to <e>, phases 36-K..35 (the loop's frame 0 follows)
  idle      the calm idle, phases 36-K..35-K twice (blinks on the first pass only)

so any frame sequence that follows those joins is seamless, and js/archo.js splices clips into
one animated WebP (each clip starts with a key frame that covers the whole canvas).

Every frame gets the same crop: Archo's head and chest. The box keeps the frame's whole width,
because her hair swings to both edges (spiral, dizzy, shake), and runs from ABOVE px above the
old top edge (row 0 of a 400 x 400 bake; the bake's own extra rows sit above it) down to the
chest line.

Output, in --out (default internal/surface/gui/assets/archo/archo-s):
  stills/<e>@360.webp   frame 0 of the loop, 360 px wide, for ui.archo.motion still and reduced motion
  stills/idle@360.webp  the idle's frame 0 (a paused idle shows it)
  anim/<clip>.webp      every clip, 300 px wide, FRAME_MS per frame; transitions at TRANS_Q
The idle shows every IDLE_STEP-th frame (its breath and sway are slow) and every frame of its
blink, holding the previous frame longer, so it decodes fewer frames per second; its two passes
keep their 36-phase lengths, so a join can follow either.
Frames all get the same delay: a mixed 67/67/66 ms pattern measured more uneven in Edge than a
uniform 66 ms (headless Edge, 2026-11-19).

The frames for patting, pressing and poking her (16 §7.1 "Touch") are not made here. They are
the pat/ folder, taken byte for byte from crayon-rig's approved one-file sample:

  --headpat FILE   archo-headpat-v3.html, SHA-256
                   d7d6a8da65f4f5b9ca42603702a0576786a7b571fd959dc9621eb8b9c46a4a09
                   (crayon-rig experiments/archo-headpat: bake.mjs draws the frames with the
                   rig, pack.py encodes them, with the crop and size above, and writes FILE)

  pat/NN.webp      the pat frames, 300 x 202
  pat/xNN.webp     the frames of the press and the pokes, 300 x 202
  pat/<face>.webp  for each other face, one sheet of cutouts, drawn over the pat frames
  pat/pat.json     each frame's pose (in file order), where each cutout goes, and the outline
                   of her head, which js/archopat.js repeats (it is needed before any file)

FILE's images are decoded from its DATA; its "happy" still and its copies of the clips are left
out. Without --headpat, pat/ stays as it is, so a rebuild of the clips cannot lose it.
--only-headpat writes pat/ and nothing else, and needs only Python.
Needs Pillow (with WebP), except for --only-headpat.

  --year DIR       anim/year.webp, the year change of the holidays: DIR is what
                   scripts/archopack/year.mjs wrote (run hat.mjs --year DIR after it). A rebuild
                   without it keeps the old one; --only-year writes it and nothing else.
"""
import argparse
import base64
import json
import os
import re
import shutil
import sys

try:
    from PIL import Image
except ImportError:
    Image = None  # enough for --only-headpat

SRC_W, CROP_BOTTOM, ABOVE = 400, 252, 18  # source px: full width, head to chest, room above the old top edge
STILL_W, ANIM_W, ANIM_Q, TRANS_Q, STILL_Q, YEAR_Q = 360, 300, 70, 60, 82, 60
FRAME_MS = 66  # crayon-rig bakes at 15 fps (66.7 ms); a whole number of ms, the same for every frame
IDLE_STEP = 2  # the idle shows every 2nd frame (7.5 fps: its breath is slow), but every frame of a blink
H = CROP_BOTTOM + ABOVE


def frames(src, clip):
    d = os.path.join(src, "_frames", clip)
    names = sorted(n for n in os.listdir(d) if n.endswith(".png"))
    if not names:
        sys.exit(f"{d}: no frames")
    out = [Image.open(os.path.join(d, n)).convert("RGBA") for n in names]
    if out[0].width != SRC_W or out[0].height < SRC_W:
        sys.exit(f"{clip} is {out[0].size}, expected {SRC_W} wide and at least {SRC_W} high")
    return out


def framed(f, width):
    extra = f.height - SRC_W  # rows the bake added above the old top edge (--top)
    top = extra - ABOVE
    c = Image.new("RGBA", (SRC_W, H), (0, 0, 0, 0))
    c.paste(f.crop((0, max(top, 0), SRC_W, extra + CROP_BOTTOM)), (0, max(-top, 0)))
    return c.resize((width, round(H * width / SRC_W)), Image.LANCZOS)


def top_clear(fr):
    """Transparent rows above the highest stroke over all frames (the ribbon's room)."""
    rows = []
    for f in fr:
        box = framed(f, SRC_W).getchannel("A").point(lambda v: 255 if v > 8 else 0).getbbox()
        rows.append(box[1] if box else H)
    return min(rows)


def held(fr):
    """The idle at IDLE_STEP: a dropped frame lengthens the one before it. Its two passes are the
    same but for the blink, so a frame where they differ (and the one after) is a blink and kept;
    each pass starts on a kept frame, so a join can follow either."""
    p = len(fr) // 2
    blink = [fr[i % p].tobytes() != fr[i % p + p].tobytes() for i in range(len(fr))]
    out, ms = [], []
    for i, f in enumerate(fr):
        keep = i % p == 0 or i % IDLE_STEP == 0 or blink[i] or blink[i - 1]
        if out and not keep:
            ms[-1] += FRAME_MS
            continue
        out.append(f)
        ms.append(FRAME_MS)
    return out, ms


def corners(f):
    """Two opposite corner pixels at alpha 1 (invisible): the encoder crops a key frame to what
    is not fully transparent, and a spliced clip's first frame must cover the whole canvas, or
    the clip before it would show through around her."""
    f = f.copy()
    for xy in ((0, 0), (f.width - 1, f.height - 1)):
        f.putpixel(xy, (255, 255, 255, 1))
    return f


def save(path, fr, q, ms=FRAME_MS):
    fr = [corners(f) for f in fr]
    fr[0].save(path, save_all=True, append_images=fr[1:], duration=ms, loop=0,
               quality=q, method=6, alpha_quality=80, minimize_size=True)
    return os.path.getsize(path)


def empty(out):
    """Empty what this script makes from the clips, and only that: pat/ and the year change stay."""
    for d in ("stills", "anim"):
        os.makedirs(os.path.join(out, d), exist_ok=True)
        for f in os.listdir(os.path.join(out, d)):
            if f != "year.webp":
                os.remove(os.path.join(out, d, f))


def year(src, out):
    fr = [framed(f, ANIM_W) for f in frames(src, "year")]
    size = save(os.path.join(out, "anim", "year.webp"), fr, YEAR_Q)
    print(f"year       {len(fr)} x {FRAME_MS} ms, {size // 1024} KB, {top_clear(frames(src, 'year'))} px clear above")


def headpat(page, out):
    """Write pat/ from the sample page's DATA. Everything is read before the old pat/ goes."""
    text = open(page, encoding="utf-8").read()
    m = re.search(r"^const DATA = (\{.*\});$", text, re.M)
    if not m:
        sys.exit(f"{page}: no DATA; expected crayon-rig's one-file headpat sample")
    d = json.loads(m.group(1))
    files = {f"{i:02d}.webp": f.pop("file") for i, f in enumerate(d["frames"])}
    files |= {f"x{i:02d}.webp": f.pop("file") for i, f in enumerate(d["extra"])}
    files |= {f"{n}.webp": f.pop("file") for n, f in d["faces"].items()}
    files = {n: base64.b64decode(b, validate=True) for n, b in files.items()}
    meta = {k: d[k] for k in ("frames", "extra", "faces", "head")}
    files["pat.json"] = (json.dumps(meta, separators=(",", ":")) + "\n").encode()
    to = os.path.join(out, "pat")
    shutil.rmtree(to, ignore_errors=True)
    os.makedirs(to)
    for n, b in files.items():
        with open(os.path.join(to, n), "wb") as f:
            f.write(b)
    print(f"pat/: {len(files) - 1} images, {sum(len(b) for n, b in files.items() if n != 'pat.json') / 1000:.1f} KB, "
          f"pat.json {len(files['pat.json']) / 1000:.1f} KB")


def main():
    root = os.path.normpath(os.path.join(os.path.dirname(__file__), "..", ".."))
    ap = argparse.ArgumentParser()
    ap.add_argument("--src", default="D:/Game/RimModManager_Upgrade/crayon-rig/characters/archo/build/clips-notalk")
    ap.add_argument("--out", default=os.path.join(root, "internal", "surface", "gui", "assets", "archo", "archo-s"))
    ap.add_argument("--headpat", metavar="FILE", help="replace pat/ from crayon-rig's headpat sample page")
    ap.add_argument("--only-headpat", action="store_true", help="write pat/ only")
    ap.add_argument("--year", metavar="DIR", help="anim/year.webp from scripts/archopack/year.mjs")
    ap.add_argument("--only-year", action="store_true", help="write anim/year.webp only")
    a = ap.parse_args()
    if a.only_headpat:
        if not a.headpat:
            ap.error("--only-headpat needs --headpat FILE")
        return headpat(a.headpat, a.out)
    if Image is None:
        sys.exit("building the clips needs Pillow (with WebP)")
    if a.only_year:
        if not a.year:
            ap.error("--only-year needs --year DIR")
        return year(a.year, a.out)
    meta = json.load(open(os.path.join(a.src, "clips.json")))
    if meta["phases"] != 36 or meta["k"] != 12:
        sys.exit(f"clips.json: phases {meta['phases']}, k {meta['k']}; js/archo.js expects 36 and 12")
    names = sorted(meta["expressions"])
    empty(a.out)
    if a.headpat:
        headpat(a.headpat, a.out)
    if a.year:
        year(a.year, a.out)
    total = trans = 0
    for n in names:
        fr = frames(a.src, n)
        clear = top_clear(fr)
        if clear < 2:
            print(f"warning: {n} touches the top edge (bake with crayon-rig --top)")
        still = os.path.join(a.out, "stills", f"{n}@360.webp")
        framed(fr[0], STILL_W).save(still, quality=STILL_Q, method=6, alpha_quality=85)
        loop = save(os.path.join(a.out, "anim", f"{n}.webp"), [framed(f, ANIM_W) for f in fr], ANIM_Q)
        t = sum(save(os.path.join(a.out, "anim", f"{n}-{s}.webp"), [framed(f, ANIM_W) for f in frames(a.src, f"{n}-{s}")], TRANS_Q)
                for s in ("in", "out"))
        size = os.path.getsize(still) + loop + t
        total += size
        trans += t
        print(f"{n:10} still {os.path.getsize(still) // 1024} KB, loop {len(fr)} x {FRAME_MS} ms {loop // 1024} KB, "
              f"in + out {t // 1024} KB, {clear} px clear above")
    idle = [framed(f, ANIM_W) for f in frames(a.src, "idle")]
    framed(frames(a.src, "idle")[0], STILL_W).save(os.path.join(a.out, "stills", "idle@360.webp"), quality=STILL_Q, method=6, alpha_quality=85)
    kept, ms = held(idle)
    s = save(os.path.join(a.out, "anim", "idle.webp"), kept, ANIM_Q, ms)
    b = save(os.path.join(a.out, "anim", "bridge.webp"), [framed(f, ANIM_W) for f in frames(a.src, "bridge")], TRANS_Q)
    total += s + b + os.path.getsize(os.path.join(a.out, "stills", "idle@360.webp"))
    print(f"idle       {len(kept)} of {len(idle)} frames ({len(kept) * 1000 / sum(ms):.1f} per s), {s // 1024} KB; bridge {b // 1024} KB")
    print(f"{len(names)} expressions, {total / 1e6:.2f} MB (transitions {(trans + b) / 1e6:.2f} MB)")


if __name__ == "__main__":
    main()
