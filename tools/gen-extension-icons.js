// 生成拓展图标（F27）：纯 Node 写 PNG，避免引入 canvas 依赖。
import { deflateSync } from 'node:zlib';
import { mkdirSync, writeFileSync } from 'node:fs';

function crc32(buf) {
  let c;
  const table = [];
  for (let n = 0; n < 256; n += 1) {
    c = n;
    for (let k = 0; k < 8; k += 1) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    table[n] = c >>> 0;
  }
  let crc = 0xffffffff;
  for (const byte of buf) crc = table[(crc ^ byte) & 0xff] ^ (crc >>> 8);
  return (crc ^ 0xffffffff) >>> 0;
}

function chunk(type, data) {
  const len = Buffer.alloc(4);
  len.writeUInt32BE(data.length);
  const typeBuf = Buffer.from(type, 'ascii');
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(Buffer.concat([typeBuf, data])));
  return Buffer.concat([len, typeBuf, data, crc]);
}

function png(size, pixels) {
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(size, 0);
  ihdr.writeUInt32BE(size, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 6; // RGBA
  const raw = Buffer.alloc((size * 4 + 1) * size);
  for (let y = 0; y < size; y += 1) {
    raw[y * (size * 4 + 1)] = 0;
    for (let x = 0; x < size; x += 1) {
      const [r, g, b, a] = pixels(x, y);
      const off = y * (size * 4 + 1) + 1 + x * 4;
      raw[off] = r;
      raw[off + 1] = g;
      raw[off + 2] = b;
      raw[off + 3] = a;
    }
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(raw)),
    chunk('IEND', Buffer.alloc(0)),
  ]);
}

const BLUE = [31, 95, 168, 255];
const WHITE = [255, 255, 255, 255];
const CLEAR = [0, 0, 0, 0];

function draw(size) {
  const radius = size * 0.22;
  const inside = (x, y) => {
    const r = radius;
    const cx = x < r ? r : x > size - 1 - r ? size - 1 - r : x;
    const cy = y < r ? r : y > size - 1 - r ? size - 1 - r : y;
    return (x - cx) ** 2 + (y - cy) ** 2 <= r * r || (x >= r && x <= size - 1 - r) || (y >= r && y <= size - 1 - r);
  };
  const check = (x, y) => {
    // 勾：斜线下行 + 斜线上行
    const s = size;
    const d1 = Math.abs((y - s * 0.55) - (x - s * 0.3) * 0.9) < s * 0.075 && x > s * 0.28 && x < s * 0.48;
    const d2 = Math.abs((y - s * 0.38) - (x - s * 0.5) * -1.2) < s * 0.075 && x > s * 0.46 && x < s * 0.74;
    return d1 || d2;
  };
  return (x, y) => {
    if (!inside(x, y)) return CLEAR;
    return check(x, y) ? WHITE : BLUE;
  };
}

mkdirSync('extension/icons', { recursive: true });
for (const size of [16, 48, 128]) {
  writeFileSync(`extension/icons/icon${size}.png`, png(size, draw(size)));
  console.log(`extension/icons/icon${size}.png`);
}
