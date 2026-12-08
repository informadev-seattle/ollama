import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { ModelUsage, ModelUsageResponse } from "@/gotypes";
import { ModelUsageView } from "./ModelUsage";

vi.mock("@/api", () => ({ getModelUsage: vi.fn() }));
vi.mock("@tanstack/react-query", () => ({ useQuery: vi.fn() }));

const model = (over: Partial<ModelUsage> = {}) =>
  new ModelUsage({
    name: "llama3.2:3b",
    gpuPercent: 78,
    cpuPercent: 22,
    processorKnown: true,
    size: 100,
    sizeVram: 78,
    contextLength: 16384,
    ...over,
  });

const render = (data: ModelUsageResponse | undefined, now?: number) =>
  renderToStaticMarkup(<ModelUsageView data={data} now={now} />);

describe("ModelUsageView", () => {
  it("shows a prompt and no colour when nothing has run", () => {
    const html = render(
      new ModelUsageResponse({ live: false, capturedAt: null, models: [] }),
    );
    expect(html).toContain(
      "Start a chat to see how your model is split between GPU and CPU.",
    );
    expect(html).not.toContain("data-tone");
    expect(html).not.toMatch(/bg-(green|yellow|red)/);
  });

  it("asks for a fresh run after the context length changed", () => {
    const html = render(
      new ModelUsageResponse({
        live: false,
        capturedAt: null,
        models: [],
        resetReason: "context_length",
      }),
    );
    expect(html).toContain("Context length changed.");
    expect(html).toContain(
      "Send a message in a chat to see the new GPU/CPU split.",
    );
    expect(html).not.toContain("Start a chat to see");
    expect(html).not.toMatch(/bg-(green|yellow|red)/);
  });

  it("shows live split with yellow tone, context and hint", () => {
    const html = render(
      new ModelUsageResponse({
        live: true,
        capturedAt: "2026-01-01T12:00:00Z",
        models: [model()],
      }),
    );
    expect(html).toContain("Loaded now");
    expect(html).toContain("llama3.2:3b");
    expect(html).toContain("16k context");
    expect(html).toContain("78% GPU · 22% CPU");
    expect(html).toContain('data-tone="yellow"');
    expect(html).toContain("width:78%");
    expect(html).toContain("Lowering the context length");
  });

  it("labels a remembered snapshot and keeps its colour", () => {
    const html = render(
      new ModelUsageResponse({
        live: false,
        capturedAt: "2026-01-01T11:56:00Z",
        models: [model({ gpuPercent: 0, cpuPercent: 100 })],
      }),
      Date.parse("2026-01-01T12:00:00Z"),
    );
    expect(html).toContain("Last run 4 min ago");
    expect(html).not.toContain("Loaded now");
    expect(html).toContain("100% CPU");
    expect(html).toContain('data-tone="red"');
  });

  it("shows green for a full-GPU model and lists several models", () => {
    const html = render(
      new ModelUsageResponse({
        live: true,
        capturedAt: "2026-01-01T12:00:00Z",
        models: [
          model({ gpuPercent: 100, cpuPercent: 0 }),
          model({ name: "other", gpuPercent: 100, cpuPercent: 0 }),
        ],
      }),
    );
    expect(html).toContain("100% GPU");
    expect(html).toContain('data-tone="green"');
    expect(html.match(/data-testid="model-usage-row"/g)).toHaveLength(2);
    expect(html).not.toContain("Lowering the context length");
  });
});
