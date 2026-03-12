#!/usr/bin/env node

const fs = require("fs");
const path = require("path");

const [inputFile, outputFile, title = "package-footprint"] = process.argv.slice(2);

if (!inputFile || !outputFile) {
  console.error("Usage: render-readme-shot.js <input.txt> <output.svg> [title]");
  process.exit(1);
}

const text = fs.readFileSync(inputFile, "utf8").replace(/\r/g, "");
const lines = text.replace(/\n$/, "").split("\n");

const escape = (value) =>
  String(value)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");

const charWidth = 9.2;
const lineHeight = 23;
const paddingX = 30;
const paddingTop = 64;
const paddingBottom = 28;
const maxColumns = lines.reduce((max, line) => Math.max(max, line.length), 0);
const width = Math.max(960, Math.ceil(maxColumns * charWidth + paddingX * 2));
const height = Math.max(540, paddingTop + paddingBottom + lines.length * lineHeight);

const tspans = lines
  .map((line, index) => {
    const y = paddingTop + index * lineHeight;
    return `<tspan x="${paddingX}" y="${y}">${escape(line)}</tspan>`;
  })
  .join("");

const svg = `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}" role="img" aria-label="${escape(title)}">
  <defs>
    <linearGradient id="bg" x1="0" x2="1" y1="0" y2="1">
      <stop offset="0%" stop-color="#111827"/>
      <stop offset="100%" stop-color="#0b1020"/>
    </linearGradient>
    <linearGradient id="chrome" x1="0" x2="1" y1="0" y2="0">
      <stop offset="0%" stop-color="#1f2937"/>
      <stop offset="100%" stop-color="#111827"/>
    </linearGradient>
    <filter id="shadow" x="-10%" y="-10%" width="120%" height="120%">
      <feDropShadow dx="0" dy="14" stdDeviation="18" flood-color="#020617" flood-opacity="0.28"/>
    </filter>
  </defs>
  <rect width="${width}" height="${height}" fill="#e5e7eb"/>
  <rect x="18" y="18" width="${width - 36}" height="${height - 36}" rx="18" fill="url(#bg)" filter="url(#shadow)"/>
  <rect x="18" y="18" width="${width - 36}" height="34" rx="18" fill="url(#chrome)"/>
  <rect x="32" y="30" width="12" height="12" rx="6" fill="#ef4444"/>
  <rect x="50" y="30" width="12" height="12" rx="6" fill="#f59e0b"/>
  <rect x="68" y="30" width="12" height="12" rx="6" fill="#10b981"/>
  <text x="${width / 2}" y="40" text-anchor="middle" fill="#cbd5e1" font-family="ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, Liberation Mono, monospace" font-size="14">${escape(title)}</text>
  <text xml:space="preserve" fill="#d1fae5" font-family="ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, Liberation Mono, monospace" font-size="17">
    ${tspans}
  </text>
</svg>
`;

fs.mkdirSync(path.dirname(outputFile), { recursive: true });
fs.writeFileSync(outputFile, svg);
