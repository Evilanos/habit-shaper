// Generates the PWA icons as PNG with no image tooling: a green rounded
// square with a white check mark that rises into an upward stroke — "a habit
// that keeps going". Run with `npm run icons`; the output is committed.
import { deflateSync } from 'node:zlib';
import { writeFileSync, mkdirSync } from 'node:fs';

const BG = [0x2f, 0x7d, 0x5d];
const FG = [0xff, 0xff, 0xff];
const OUT = new URL('../public/icons/', import.meta.url);
mkdirSync(OUT, { recursive: true });

const CRC_TABLE = Array.from({ length: 256 }, (_, n) => {
  let c = n;
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  return c >>> 0;
});
const crc32 = (buf) => {
  let c = 0xffffffff;
  for (const b of buf) c = CRC_TABLE[(c ^ b) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
};
const chunk = (type, data) => {
  const len = Buffer.alloc(4);
  len.writeUInt32BE(data.length);
  const body = Buffer.concat([Buffer.from(type), data]);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(body));
  return Buffer.concat([len, body, crc]);
};

function png(size, rgba) {
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(size, 0);
  ihdr.writeUInt32BE(size, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 6; // RGBA
  const raw = Buffer.alloc((size * 4 + 1) * size);
  for (let y = 0; y < size; y++) {
    raw[y * (size * 4 + 1)] = 0;
    rgba.copy(raw, y * (size * 4 + 1) + 1, y * size * 4, (y + 1) * size * 4);
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(raw, { level: 9 })),
    chunk('IEND', Buffer.alloc(0)),
  ]);
}

function distToSegment(px, py, [ax, ay], [bx, by]) {
  const dx = bx - ax;
  const dy = by - ay;
  const t = Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / (dx * dx + dy * dy)));
  return Math.hypot(px - (ax + t * dx), py - (ay + t * dy));
}

function insideRoundedRect(x, y, radius) {
  const cx = Math.min(Math.max(x, radius), 1 - radius);
  const cy = Math.min(Math.max(y, radius), 1 - radius);
  return Math.hypot(x - cx, y - cy) <= radius;
}

/**
 * Renders in unit coordinates with 4×4 supersampling.
 * `inset` shrinks the glyph toward the centre (maskable safe zone).
 */
function render(size, { radius, inset }) {
  const buf = Buffer.alloc(size * size * 4);
  const scale = 1 - inset * 2;
  const pt = (x, y) => [inset + x * scale, inset + y * scale];
  const stroke = [pt(0.24, 0.54), pt(0.42, 0.71), pt(0.76, 0.3)];
  const width = 0.085 * scale;
  const S = 4;

  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      let bg = 0;
      let fg = 0;
      for (let sy = 0; sy < S; sy++) {
        for (let sx = 0; sx < S; sx++) {
          const ux = (x + (sx + 0.5) / S) / size;
          const uy = (y + (sy + 0.5) / S) / size;
          if (!insideRoundedRect(ux, uy, radius)) continue;
          bg++;
          const d = Math.min(distToSegment(ux, uy, stroke[0], stroke[1]), distToSegment(ux, uy, stroke[1], stroke[2]));
          if (d <= width / 2) fg++;
        }
      }
      const i = (y * size + x) * 4;
      const a = bg / (S * S);
      const f = bg === 0 ? 0 : fg / bg;
      for (let c = 0; c < 3; c++) buf[i + c] = Math.round(BG[c] * (1 - f) + FG[c] * f);
      buf[i + 3] = Math.round(a * 255);
    }
  }
  return png(size, buf);
}

const files = {
  'icon-192.png': render(192, { radius: 0.22, inset: 0 }),
  'icon-512.png': render(512, { radius: 0.22, inset: 0 }),
  // Maskable icons are cropped by the OS: full-bleed background, glyph kept
  // inside the central 80% safe zone.
  'icon-maskable-512.png': render(512, { radius: 0, inset: 0.12 }),
  'apple-touch-icon.png': render(180, { radius: 0, inset: 0.06 }),
};
for (const [name, data] of Object.entries(files)) {
  writeFileSync(new URL(name, OUT), data);
  console.log('wrote', name, data.length, 'bytes');
}
