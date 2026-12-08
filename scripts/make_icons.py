#!/usr/bin/env python3
"""بيولّد أيقونة التطبيق من رسمة واحدة (كرت + إشارة) لكل الأماكن.

    python3 scripts/make_icons.py

المخرجات:
  app/assets/icon/app_icon.png                     1024 master (المصدر)
  app/windows/runner/resources/app_icon.ico        16..256 متعدد المقاسات
  app/android/.../mipmap-*/ic_launcher.png         أيقونة قديمة (مربع)
  app/android/.../mipmap-*/ic_launcher_foreground.png   طبقة أندرويد التكيفية
  app/android/.../mipmap-anydpi-v26/ic_launcher.xml
  app/android/.../values/ic_launcher_background.xml

محتاج Pillow بس (مش جزء من بناء التطبيق).
"""
import os
import sys

from PIL import Image, ImageDraw

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
APP = os.path.join(ROOT, "app")
RES = os.path.join(APP, "android", "app", "src", "main", "res")

TEAL = (11, 107, 91, 255)      # أرضية الأيقونة
AMBER = (242, 169, 59, 255)    # شريحة الكارت (لمسة واحدة)
WHITE = (255, 255, 255, 255)

# الهندسة في مساحة 1024×1024
CFG = dict(
    fan_cy=493, dot_r=64, arcs=(190, 330), stroke=84, a0=203, a1=337,
    card=(128, 643, 896, 903), card_r=52,
    chip=(198, 672, 332, 742), chip_r=13,
    notch_r=28,
)


def _bbox(cfg):
    return cfg["fan_cy"] - max(cfg["arcs"]) - cfg["stroke"] / 2, cfg["card"][3]


def glyph(size_px, scale, chip=True):
    """الكارت + الإشارة، على خلفية شفافة، بارتفاع scale×size_px."""
    cfg = CFG
    sg = size_px * 4
    top, bot = _bbox(cfg)
    gh = bot - top
    k = (scale * sg) / gh
    cy = (top + bot) / 2

    def t(x, y):
        return (x - 512) * k + sg / 2, (y - cy) * k + sg / 2

    img = Image.new("RGBA", (sg, sg), (0, 0, 0, 0))
    card = Image.new("RGBA", (sg, sg), (0, 0, 0, 0))
    cd = ImageDraw.Draw(card)
    x0, y0 = t(cfg["card"][0], cfg["card"][1])
    x1, y1 = t(cfg["card"][2], cfg["card"][3])
    cd.rounded_rectangle([x0, y0, x1, y1], radius=cfg["card_r"] * k, fill=WHITE)
    if chip:
        a, b = t(cfg["chip"][0], cfg["chip"][1])
        c, d = t(cfg["chip"][2], cfg["chip"][3])
        cd.rounded_rectangle([a, b, c, d], radius=cfg["chip_r"] * k, fill=AMBER)
    # فتحتا التذكرة على الجنبين — هما اللي بيمنعوا إن الشكل يبقى مستطيل عادي
    mr = cfg["notch_r"] * k
    mcy = t(512, (cfg["card"][1] + cfg["card"][3]) / 2)[1]
    for xc in (x0, x1):
        cd.ellipse([xc - mr, mcy - mr, xc + mr, mcy + mr], fill=(0, 0, 0, 0))
    img = Image.alpha_composite(img, card)

    d = ImageDraw.Draw(img)
    r = cfg["dot_r"]
    p = t(512 - r, cfg["fan_cy"] - r)
    q = t(512 + r, cfg["fan_cy"] + r)
    d.ellipse([p[0], p[1], q[0], q[1]], fill=WHITE)
    for r in cfg["arcs"]:
        p = t(512 - r, cfg["fan_cy"] - r)
        q = t(512 + r, cfg["fan_cy"] + r)
        d.arc([p[0], p[1], q[0], q[1]], cfg["a0"], cfg["a1"],
              fill=WHITE, width=max(1, int(cfg["stroke"] * k)))
    return img.resize((size_px, size_px), Image.LANCZOS)


def icon(size_px, scale=0.74, radius_frac=0.225):
    """الأيقونة الكاملة: أرضية بمربع دائري + الرسمة فوقها."""
    sg = size_px * 4
    tile = Image.new("RGBA", (sg, sg), (0, 0, 0, 0))
    ImageDraw.Draw(tile).rounded_rectangle(
        [0, 0, sg - 1, sg - 1], radius=int(radius_frac * sg), fill=TEAL)
    g = glyph(size_px, scale, chip=size_px >= 24).resize((sg, sg), Image.LANCZOS)
    return Image.alpha_composite(tile, g).resize((size_px, size_px), Image.LANCZOS)


def adaptive_foreground(size_px):
    """طبقة أندرويد التكيفية: الرسمة في 66% من الكانفس (المنطقة الآمنة)."""
    return glyph(size_px, 0.66)


def main():
    written = []

    def save(img, *path):
        full = os.path.join(*path)
        os.makedirs(os.path.dirname(full), exist_ok=True)
        img.save(full)
        written.append(os.path.relpath(full, ROOT))

    master = icon(1024)
    save(master, APP, "assets", "icon", "app_icon.png")
    master.save(os.path.join(APP, "windows", "runner", "resources", "app_icon.ico"),
                sizes=[(16, 16), (20, 20), (24, 24), (32, 32), (40, 40), (48, 48),
                       (64, 64), (128, 128), (256, 256)])
    written.append("app/windows/runner/resources/app_icon.ico")

    # أندرويد: مقاسات الـ mipmap الرسمية
    densities = {"mdpi": 1.0, "hdpi": 1.5, "xhdpi": 2.0, "xxhdpi": 3.0, "xxxhdpi": 4.0}
    for name, mult in densities.items():
        save(icon(int(48 * mult)), RES, f"mipmap-{name}", "ic_launcher.png")
        save(adaptive_foreground(int(108 * mult)),
             RES, f"mipmap-{name}", "ic_launcher_foreground.png")

    xml = """<?xml version="1.0" encoding="utf-8"?>
<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@color/ic_launcher_background"/>
    <foreground android:drawable="@mipmap/ic_launcher_foreground"/>
</adaptive-icon>
"""
    full = os.path.join(RES, "mipmap-anydpi-v26", "ic_launcher.xml")
    os.makedirs(os.path.dirname(full), exist_ok=True)
    with open(full, "w", encoding="utf-8") as f:
        f.write(xml)
    written.append("app/android/app/src/main/res/mipmap-anydpi-v26/ic_launcher.xml")

    colors = """<?xml version="1.0" encoding="utf-8"?>
<resources>
    <color name="ic_launcher_background">#0B6B5B</color>
</resources>
"""
    full = os.path.join(RES, "values", "ic_launcher_background.xml")
    os.makedirs(os.path.dirname(full), exist_ok=True)
    with open(full, "w", encoding="utf-8") as f:
        f.write(colors)
    written.append("app/android/app/src/main/res/values/ic_launcher_background.xml")

    print("\n".join(written))
    print(f"\n{len(written)} ملف اتكتبوا")


if __name__ == "__main__":
    sys.exit(main())
