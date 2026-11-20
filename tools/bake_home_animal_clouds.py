"""Bake the supplied five-animal artwork into the home renderer's point format.

Requires Pillow and NumPy. Run from the repository root:
    python tools/bake_home_animal_clouds.py

The source image stays outside the runtime bundle; the generated point cloud is
loaded on demand by the homepage. Pass --preview DIR for comparison images.
"""

import argparse
import base64
import json
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / 'assets/partners/\u5149\u7c92\u5e7b\u5f71\u4e94\u517d\u8096\u50cf.png'
OUTPUT = ROOT / 'frontend/src/components/home/ambientAnimalClouds.json'
COUNT = 49152
# Coordinates are pixels in the 1254 x 1254 original, with background spacing
# retained around each image so that stray light particles remain in place.
CROPS = {
    'lion': (0, 0, 418, 620),
    'tiger': (418, 0, 836, 620),
    'leopard': (836, 0, 1254, 620),
    'elephant': (0, 620, 655, 1254),
    'eagle': (655, 620, 1254, 1254),
}


def morton(x, y):
    result = np.zeros(len(x), dtype=np.uint32)
    for bit in range(10):
        result |= ((x >> bit) & 1) << (bit * 2)
        result |= ((y >> bit) & 1) << (bit * 2 + 1)
    return result


def bake(image, name, crop, seed, preview_dir):
    pixels = np.asarray(image.crop(crop), dtype=np.float32) / 255
    height, width = pixels.shape[:2]
    luminance = pixels @ np.array([0.2126, 0.7152, 0.0722], dtype=np.float32)
    # Ignore the black backdrop while sampling dark facial detail as well as
    # bright filaments. Bright pixels get more points without becoming solid.
    mask = np.max(pixels, axis=2) > 7 / 255
    ys, xs = np.nonzero(mask)
    if len(xs) < COUNT:
        raise ValueError(f'{name}: not enough foreground pixels to sample')
    rng = np.random.default_rng(seed)
    weights = 0.12 + np.sqrt(luminance[ys, xs])
    selected = rng.choice(len(xs), COUNT, replace=False, p=weights / weights.sum())
    sx, sy = xs[selected], ys[selected]
    order = np.argsort(morton((sx * 1023 // (width - 1)).astype(np.uint32),
                              (sy * 1023 // (height - 1)).astype(np.uint32)), kind='stable')
    sx, sy = sx[order], sy[order]

    x = (sx + rng.uniform(-0.35, 0.35, COUNT)).clip(0, width - 1) / (width - 1)
    y = (sy + rng.uniform(-0.35, 0.35, COUNT)).clip(0, height - 1) / (height - 1)
    qx = np.rint(x * 65535).astype(np.uint16)
    qy = np.rint(y * 65535).astype(np.uint16)
    # A shallow, smooth relief keeps source detail registered during motion.
    dx = (x - 0.5) / 0.65
    dy = (y - 0.48) / 0.75
    dome = np.exp(-1.7 * (dx * dx + dy * dy))
    depth = 0.025 + 0.09 * dome
    nx = 0.16 * dx * dome
    ny = -0.16 * dy * dome
    packed = np.empty((COUNT, 10), dtype=np.uint8)
    packed[:, 0] = qx & 255
    packed[:, 1] = qx >> 8
    packed[:, 2] = qy & 255
    packed[:, 3] = qy >> 8
    packed[:, 4] = np.rint(depth / 0.28 * 255).astype(np.uint8)
    packed[:, 5:8] = np.rint(pixels[sy, sx] * 255).astype(np.uint8)
    packed[:, 8] = np.rint((nx + 1) * 127.5).astype(np.uint8)
    packed[:, 9] = np.rint((ny + 1) * 127.5).astype(np.uint8)

    if preview_dir:
        preview = Image.new('RGB', (width, height), 'black')
        draw = ImageDraw.Draw(preview)
        for px, py, color in zip(sx, sy, packed[:, 5:8]):
            draw.point((int(px), int(py)), fill=tuple(map(int, color)))
        preview.save(preview_dir / f'{name}.png')

    return {'aspect': round(height / width, 6),
            'data': base64.b64encode(packed.T.copy().tobytes()).decode('ascii')}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--preview', type=Path)
    args = parser.parse_args()
    if args.preview:
        args.preview.mkdir(parents=True, exist_ok=True)
    image = Image.open(SOURCE).convert('RGB')
    if image.size != (1254, 1254):
        raise ValueError(f'Unexpected source image dimensions: {image.size}')
    shapes = {name: bake(image, name, crop, 1729 + index, args.preview)
              for index, (name, crop) in enumerate(CROPS.items())}
    result = {'format': 'xy16-z8-rgb8-normalxy8-planar-v2', 'points': COUNT, 'shapes': shapes}
    OUTPUT.write_text(json.dumps(result, separators=(',', ':')) + '\n', encoding='utf-8')
    print(f'Wrote {OUTPUT} ({OUTPUT.stat().st_size} bytes)')


if __name__ == '__main__':
    main()
