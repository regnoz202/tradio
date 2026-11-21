function normalize(path: string): string {
  const windows = /^[a-zA-Z]:[\\/]/.test(path) || path.startsWith("\\\\");
  const unified = path.replace(/[\\/]+/g, "/").replace(/\/$/, "");
  return windows ? unified.toLowerCase() : unified;
}

export function isWithin(dir: string, root: string): boolean {
  if (!dir || !root) {
    return false;
  }
  const d = normalize(dir);
  const r = normalize(root);
  return d === r || d.startsWith(`${r}/`);
}

export function samePath(a: string, b: string): boolean {
  return normalize(a) === normalize(b);
}
