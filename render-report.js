#!/usr/bin/env node

const fs = require("fs");
const path = require("path");

const [packagesFile, managersFile, metaFile, outDir] = process.argv.slice(2);

if (!packagesFile || !managersFile || !metaFile || !outDir) {
  console.error("Usage: render-report.js <packages.tsv> <managers.tsv> <meta.tsv> <out-dir>");
  process.exit(1);
}

function parseTsv(file) {
  const raw = fs.readFileSync(file, "utf8").trim();
  if (!raw) {
    return [];
  }

  const [headerLine, ...lines] = raw.split(/\r?\n/);
  const headers = headerLine.split("\t");

  return lines
    .filter(Boolean)
    .map((line) => {
      const values = line.split("\t");
      return headers.reduce((record, header, index) => {
        record[header] = values[index] ?? "";
        return record;
      }, {});
    });
}

function humanKb(kbValue) {
  const kb = Number(kbValue) || 0;
  const bytes = kb * 1024;
  const units = ["B", "KB", "MB", "GB", "TB"];
  let size = bytes;
  let unitIndex = 0;

  while (size >= 1024 && unitIndex < units.length - 1) {
    size /= 1024;
    unitIndex += 1;
  }

  if (unitIndex === 0) {
    return `${Math.round(size)} ${units[unitIndex]}`;
  }

  return `${size.toFixed(size >= 10 ? 1 : 2)} ${units[unitIndex]}`;
}

function pad(value, width) {
  return String(value).padEnd(width, " ");
}

function padLeft(value, width) {
  return String(value).padStart(width, " ");
}

function shorten(value, width) {
  const text = String(value || "");
  if (text.length <= width) {
    return text;
  }
  if (width <= 3) {
    return text.slice(0, width);
  }
  return `${text.slice(0, Math.max(0, width - 3))}...`;
}

function formatTable(rows, rightAligned = []) {
  const widths = [];

  rows.forEach((row) => {
    row.forEach((cell, index) => {
      widths[index] = Math.max(widths[index] || 0, String(cell).length);
    });
  });

  return rows
    .map((row) =>
      row
        .map((cell, index) => {
          const text = String(cell);
          return rightAligned.includes(index) ? padLeft(text, widths[index]) : pad(text, widths[index]);
        })
        .join("  ")
        .trimEnd()
    )
    .join("\n");
}

const packages = parseTsv(packagesFile)
  .map((item) => ({
    ...item,
    size_kb: Number(item.size_kb) || 0,
  }))
  .sort((left, right) => {
    if (left.manager !== right.manager) {
      return left.manager.localeCompare(right.manager);
    }
    if (right.size_kb !== left.size_kb) {
      return right.size_kb - left.size_kb;
    }
    return left.name.localeCompare(right.name);
  });

const managers = parseTsv(managersFile)
  .map((item) => ({
    ...item,
    package_count: Number(item.package_count) || 0,
    install_kb: Number(item.install_kb) || 0,
    cache_kb: Number(item.cache_kb) || 0,
  }))
  .sort((left, right) => {
    if (right.install_kb !== left.install_kb) {
      return right.install_kb - left.install_kb;
    }
    return left.display_name.localeCompare(right.display_name);
  });

const meta = Object.fromEntries(parseTsv(metaFile).map((item) => [item.key, item.value]));
const packagesByManager = new Map();

packages.forEach((item) => {
  const current = packagesByManager.get(item.manager) || [];
  current.push(item);
  packagesByManager.set(item.manager, current);
});

const totalPackages = managers.reduce((sum, manager) => sum + manager.package_count, 0);
const totalInstallKb = managers.reduce((sum, manager) => sum + manager.install_kb, 0);
const totalCacheKb = managers.reduce((sum, manager) => sum + manager.cache_kb, 0);

const summaryRows = [
  ["manager", "items", "installed", "cache", "install roots", "cache roots"],
  ...managers.map((manager) => [
    manager.display_name,
    String(manager.package_count),
    humanKb(manager.install_kb),
    humanKb(manager.cache_kb),
    shorten(manager.install_roots || "none", 46),
    shorten(manager.cache_roots || "none", 46),
  ]),
];

const summaryTable = formatTable(summaryRows, [1]);
const summaryLines = [
  "PACKAGE FOOTPRINT SNAPSHOT",
  `generated: ${meta.generated_at || ""}`,
  `host:      ${meta.host || ""}`,
  `os:        ${meta.os || ""}`,
  `managers:  ${managers.length}`,
  `packages:  ${totalPackages}`,
  `installed: ${humanKb(totalInstallKb)}`,
  `cache:     ${humanKb(totalCacheKb)}`,
  "",
  "MANAGER SUMMARY",
  summaryTable,
];

const reportLines = [...summaryLines];

managers.forEach((manager) => {
  const items = packagesByManager.get(manager.manager) || [];
  const headerRows = [
    ["type", "package", "version", "size"],
    ["----", "-------", "-------", "----"],
  ];
  const table = formatTable(headerRows);

  reportLines.push("");
  reportLines.push("=".repeat(92));
  reportLines.push(`${manager.display_name.toUpperCase()} [${manager.manager}]`);
  reportLines.push(`items:         ${manager.package_count}`);
  reportLines.push(`installed:     ${humanKb(manager.install_kb)}`);
  reportLines.push(`cache:         ${humanKb(manager.cache_kb)}`);
  reportLines.push(`install roots: ${manager.install_roots || "none"}`);
  reportLines.push(`cache roots:   ${manager.cache_roots || "none"}`);
  reportLines.push(`bin roots:     ${manager.bin_roots || "none"}`);
  if (manager.notes) {
    reportLines.push(`notes:         ${manager.notes}`);
  }
  reportLines.push("");
  reportLines.push(table);

  items.forEach((item) => {
    const displayName = shorten(item.name, 32);
    const displayVersion = shorten(item.version || "-", 18);

    reportLines.push(
      `${pad(item.kind, 8)}  ${pad(displayName, 32)}  ${pad(displayVersion, 18)}  ${padLeft(humanKb(item.size_kb), 10)}`.trimEnd()
    );
    if (displayName !== item.name) {
      reportLines.push(`  package: ${item.name}`);
    }
    if (displayVersion !== (item.version || "-")) {
      reportLines.push(`  version: ${item.version}`);
    }
    reportLines.push(`  path:    ${item.path || "none"}`);
    if (item.notes) {
      reportLines.push(`  note:    ${item.notes}`);
    }
  });
});

const summaryText = `${summaryLines.join("\n")}\n`;
const reportText = `${reportLines.join("\n")}\n`;
const snapshot = {
  meta,
  managers,
  packages,
};

fs.mkdirSync(outDir, { recursive: true });
fs.writeFileSync(path.join(outDir, "snapshot.json"), JSON.stringify(snapshot, null, 2));
fs.writeFileSync(path.join(outDir, "summary.txt"), summaryText);
fs.writeFileSync(path.join(outDir, "report.txt"), reportText);
