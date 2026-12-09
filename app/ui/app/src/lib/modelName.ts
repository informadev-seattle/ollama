// Matches the server's normalisation closely enough for matching list entries:
// case-insensitive, and "name" is the same model as "name:latest".
export function normalizeModelName(name: string): string {
  return name
    .trim()
    .toLowerCase()
    .replace(/:latest$/, "");
}
