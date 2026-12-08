import clsx from "clsx";
import { useQuery } from "@tanstack/react-query";
import type { ModelUsage, ModelUsageResponse } from "@/gotypes";
import { getModelUsage } from "@/api";
import {
  formatAgo,
  formatContext,
  usageTone,
  type UsageTone,
} from "@/lib/modelUsage";

const toneStyles: Record<
  UsageTone,
  { text: string; dot: string; gpu: string; cpu: string; label: string }
> = {
  green: {
    text: "text-green-700 dark:text-green-400",
    dot: "bg-green-600 dark:bg-green-400",
    gpu: "bg-green-600 dark:bg-green-400",
    cpu: "bg-green-600/25 dark:bg-green-400/25",
    label: "Fully on GPU",
  },
  yellow: {
    text: "text-yellow-700 dark:text-yellow-400",
    dot: "bg-yellow-500 dark:bg-yellow-400",
    gpu: "bg-yellow-500 dark:bg-yellow-400",
    cpu: "bg-yellow-500/25 dark:bg-yellow-400/25",
    label: "Partly on CPU",
  },
  red: {
    text: "text-red-700 dark:text-red-400",
    dot: "bg-red-600 dark:bg-red-400",
    gpu: "bg-red-600 dark:bg-red-400",
    cpu: "bg-red-600/25 dark:bg-red-400/25",
    label: "Mostly on CPU",
  },
};

function splitText(m: ModelUsage): string {
  if (!m.processorKnown) return "GPU/CPU split unknown";
  if (m.cpuPercent === 0) return "100% GPU";
  if (m.gpuPercent === 0) return "100% CPU";
  return `${m.gpuPercent}% GPU · ${m.cpuPercent}% CPU`;
}

function ModelRow({ m }: { m: ModelUsage }) {
  const tone = m.processorKnown ? usageTone(m.gpuPercent, m.cpuPercent) : null;
  const styles = tone ? toneStyles[tone] : null;
  return (
    <li className="space-y-1.5" data-testid="model-usage-row">
      <div className="flex items-baseline justify-between gap-3">
        <span className="truncate text-sm font-medium text-zinc-950 dark:text-white">
          {m.name}
        </span>
        {m.contextLength > 0 && (
          <span className="flex-shrink-0 text-xs text-zinc-500 dark:text-zinc-400">
            {formatContext(m.contextLength)}
          </span>
        )}
      </div>
      <div
        role="img"
        aria-label={splitText(m)}
        className={clsx(
          "flex h-1.5 w-full overflow-hidden rounded-full",
          styles ? styles.cpu : "bg-neutral-200 dark:bg-neutral-700",
        )}
      >
        {styles && (
          <div
            className={clsx("h-full", styles.gpu)}
            style={{ width: `${m.gpuPercent}%` }}
            data-testid="model-usage-gpu-bar"
          />
        )}
      </div>
      <div className="flex items-center gap-2 text-xs">
        {styles && (
          <span
            aria-hidden="true"
            className={clsx("h-2 w-2 rounded-full", styles.dot)}
            data-testid="model-usage-dot"
          />
        )}
        <span
          className={clsx(
            "font-medium",
            styles ? styles.text : "text-zinc-500 dark:text-zinc-400",
          )}
          data-tone={tone ?? undefined}
        >
          {splitText(m)}
        </span>
        {styles && (
          <span className="text-zinc-500 dark:text-zinc-400">
            {styles.label}
          </span>
        )}
      </div>
    </li>
  );
}

export function ModelUsageView({
  data,
  now,
}: {
  data?: ModelUsageResponse;
  now?: number;
}) {
  const models = data?.models ?? [];
  if (models.length === 0 && data?.resetReason) {
    return (
      <p
        className="text-xs text-zinc-500 dark:text-zinc-400"
        data-testid="model-usage-reset"
      >
        {data.resetReason === "context_length"
          ? "Context length changed."
          : "Ollama was restarted."}{" "}
        Send a message in a chat to see the new GPU/CPU split.
      </p>
    );
  }
  if (models.length === 0) {
    return (
      <p className="text-xs text-zinc-500 dark:text-zinc-400">
        Start a chat to see how your model is split between GPU and CPU.
      </p>
    );
  }

  const partlyOnCpu = models.some((m) => m.processorKnown && m.cpuPercent > 0);
  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between text-xs text-zinc-500 dark:text-zinc-400">
        <span className="font-medium uppercase tracking-wider">
          Model placement
        </span>
        <span>
          {data?.live
            ? "Loaded now"
            : data?.capturedAt
              ? `Last run ${formatAgo(data.capturedAt, now)}`
              : "Last run"}
        </span>
      </div>
      <ul className="space-y-3">
        {models.map((m) => (
          <ModelRow key={m.name} m={m} />
        ))}
      </ul>
      {partlyOnCpu && (
        <p className="text-xs text-zinc-500 dark:text-zinc-400">
          Lowering the context length can fit more of the model on your GPU.
        </p>
      )}
    </div>
  );
}

export function ModelUsageCard() {
  const { data } = useQuery({
    queryKey: ["modelUsage"],
    queryFn: getModelUsage,
    refetchInterval: 3000,
  });
  return <ModelUsageView data={data} />;
}
