// Generates the panel's icons from the logo in the sidebar: a query going
// down through two plugins to the one that answers.
//
//   npm run icons
//
// Writes into public/, which Vite copies to the root of the build. Only
// Node's built-ins are used (zlib for PNG compression).

import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { crc32, deflateSync } from 'node:zlib';

// Dark theme tokens: --ground, --ink, --acc.
const GROUND = '#0E1820';
const INK = '#E4ECF1';
const ACCENT = '#4FC3CC';

// The drawing on a 32×32 canvas.
const RADIUS = 7; // corners of the background
const circles = [
  { y: 7, r: 4, color: INK, hole: 2 },
  { y: 16, r: 4, color: INK, hole: 2 },
  { y: 25, r: 4.5, color: ACCENT, hole: 0 },
];

const out = join(dirname(fileURLToPath(import.meta.url)), '..', 'public');
mkdirSync(out, { recursive: true });

const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="${RADIUS}" fill="${GROUND}"/><path d="M16 7v18" stroke="${INK}" stroke-width="2"/>${circles
  .map(
    (c) =>
      `<circle cx="16" cy="${c.y}" r="${c.r}" fill="${c.color}"/>` +
      (c.hole ? `<circle cx="16" cy="${c.y}" r="${c.hole}" fill="${GROUND}"/>` : ''),
  )
  .join('')}</svg>\n`;

const rgb = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));

/** Color of the drawing at a point, or null outside the rounded square. */
function colorAt(x, y, rounded) {
  if (rounded) {
    const dx = Math.max(RADIUS - x, x - (32 - RADIUS), 0);
    const dy = Math.max(RADIUS - y, y - (32 - RADIUS), 0);
    if (Math.hypot(dx, dy) > RADIUS) return null;
  }
  for (const c of circles) {
    const d = Math.hypot(x - 16, y - c.y);
    if (d <= c.r) return d <= c.hole ? GROUND : c.color;
  }
  return Math.abs(x - 16) <= 1 && y >= 7 && y <= 25 ? INK : GROUND;
}

/** Renders a PNG, averaging SAMPLES² points per pixel for smooth edges. */
function png(size, rounded) {
  const SAMPLES = 6;
  const rows = [];
  for (let py = 0; py < size; py++) {
    const row = Buffer.alloc(1 + size * 4); // first byte: filter type 0 (none)
    for (let px = 0; px < size; px++) {
      const sum = [0, 0, 0];
      let hits = 0;
      for (let i = 0; i < SAMPLES * SAMPLES; i++) {
        const x = ((px + ((i % SAMPLES) + 0.5) / SAMPLES) * 32) / size;
        const y = ((py + (Math.floor(i / SAMPLES) + 0.5) / SAMPLES) * 32) / size;
        const c = colorAt(x, y, rounded);
        if (!c) continue;
        hits++;
        rgb(c).forEach((v, k) => (sum[k] += v));
      }
      if (hits) row.set([...sum.map((v) => Math.round(v / hits)), Math.round((255 * hits) / SAMPLES ** 2)], 1 + px * 4);
    }
    rows.push(row);
  }

  const chunk = (type, data) => {
    const len = Buffer.alloc(4);
    len.writeUInt32BE(data.length);
    const typed = Buffer.concat([Buffer.from(type, 'ascii'), data]);
    const crc = Buffer.alloc(4);
    crc.writeUInt32BE(crc32(typed));
    return Buffer.concat([len, typed, crc]);
  };
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(size, 0);
  ihdr.writeUInt32BE(size, 4);
  ihdr[8] = 8; // bits per channel
  ihdr[9] = 6; // RGBA
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(Buffer.concat(rows))),
    chunk('IEND', Buffer.alloc(0)),
  ]);
}

writeFileSync(join(out, 'favicon.svg'), svg);
writeFileSync(join(out, 'favicon-32.png'), png(32, true));
// iOS rounds the corners itself and shows transparency as black.
writeFileSync(join(out, 'apple-touch-icon.png'), png(180, false));
console.log(`icons written to ${out}`);
