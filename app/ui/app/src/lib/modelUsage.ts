export type UsageTone = "green" | "yellow" | "red";

// usageTone colours a model's GPU/CPU split: green when fully on the GPU, red
// when more than half of it runs on the CPU, yellow in between.
export function usageTone(gpuPercent: number, cpuPercent: number): UsageTone {
  if (cpuPercent > 50) return "red";
  if (cpuPercent === 0 && gpuPercent === 100) return "green";
  return "yellow";
}

// formatContext renders a context length like "16k context".
export function formatContext(tokens: number): string {
  if (tokens >= 1024) {
    const k = tokens / 1024;
    return `${Number.isInteger(k) ? k : k.toFixed(1)}k context`;
  }
  return `${tokens} context`;
}

export function formatAgo(
  capturedAt: string,
  now: number = Date.now(),
): string {
  const secs = Math.max(0, Math.round((now - Date.parse(capturedAt)) / 1000));
  if (secs < 60) return "just now";
  const mins = Math.floor(secs / 60);
  if (mins < 60) return `${mins} min ago`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours} h ago`;
  return `${Math.floor(hours / 24)} d ago`;
}
