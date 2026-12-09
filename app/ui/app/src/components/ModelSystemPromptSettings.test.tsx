import { act, create, type ReactTestRenderer } from "react-test-renderer";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { normalizeModelName } from "@/lib/modelName";
import {
  ModelSystemPromptSettingsView,
  type ModelSystemPromptSettingsViewProps,
} from "./ModelSystemPromptSettings";

vi.mock("@/api", () => ({
  getModels: vi.fn(),
  getModelSystemPrompts: vi.fn(),
  setModelSystemPrompt: vi.fn(),
  deleteModelSystemPrompt: vi.fn(),
}));
vi.mock("@tanstack/react-query", () => ({
  useQuery: vi.fn(),
  useQueryClient: vi.fn(),
}));

const onSave = vi.fn<(m: string, p: string) => Promise<void>>();
const onClear = vi.fn<(m: string) => Promise<void>>();
const onRetry = vi.fn();

function props(
  over: Partial<ModelSystemPromptSettingsViewProps> = {},
): ModelSystemPromptSettingsViewProps {
  return {
    models: ["llama3.2", "qwen3:8b"],
    modelsError: false,
    prompts: [],
    maxLength: 20,
    onSave,
    onClear,
    onRetry,
    ...over,
  };
}

async function render(
  over: Partial<ModelSystemPromptSettingsViewProps> = {},
): Promise<ReactTestRenderer> {
  let r!: ReactTestRenderer;
  await act(async () => {
    r = create(<ModelSystemPromptSettingsView {...props(over)} />);
  });
  return r;
}

const byTestId = (r: ReactTestRenderer, id: string) =>
  r.root.findByProps({ "data-testid": id });
const text = (r: ReactTestRenderer) => JSON.stringify(r.toJSON());
function button(r: ReactTestRenderer, label: string) {
  const found = r.root.find(
    (n) =>
      typeof n.props.onClick === "function" &&
      (Array.isArray(n.props.children)
        ? n.props.children.join("")
        : n.props.children) === label &&
      // the Button wrapper; its inner DOM button repeats the same props
      n.type !== "button",
  );
  return found;
}
const change = (r: ReactTestRenderer, v: string) =>
  act(async () => {
    byTestId(r, "system-prompt-text").props.onChange({ target: { value: v } });
  });

describe("ModelSystemPromptSettingsView", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    onSave.mockResolvedValue(undefined);
    onClear.mockResolvedValue(undefined);
  });

  it("normalizes :latest and case", () => {
    expect(normalizeModelName(" Llama3.2:Latest ")).toBe("llama3.2");
    expect(normalizeModelName("qwen3:8b")).toBe("qwen3:8b");
  });

  it("shows an empty state when no models are installed", async () => {
    const r = await render({ models: [] });
    expect(text(r)).toContain("No models installed yet");
    expect(() => byTestId(r, "system-prompt-model")).toThrow();
  });

  it("shows an error with retry when the server is unreachable", async () => {
    const r = await render({ models: undefined, modelsError: true });
    expect(text(r)).toContain("Can");
    expect(text(r)).toContain("reach Ollama");
    await act(async () => button(r, "Retry").props.onClick());
    expect(onRetry).toHaveBeenCalled();
  });

  it("still lists saved prompts when the server is unreachable", async () => {
    const r = await render({
      models: undefined,
      modelsError: true,
      prompts: [{ model: "llama3.2:latest", prompt: "Be terse." }],
    });
    expect(text(r)).toContain("Models with saved prompts are still shown");
    expect(byTestId(r, "system-prompt-text").props.value).toBe("Be terse.");
  });

  it("selects a model, saves a trimmed prompt", async () => {
    const r = await render();
    expect(byTestId(r, "system-prompt-model").props.value).toBe("llama3.2");
    await act(async () =>
      byTestId(r, "system-prompt-model").props.onChange({
        target: { value: "qwen3:8b" },
      }),
    );
    await change(r, "  Answer in French.  ");
    expect(
      byTestId(r, "system-prompt-counter").props.children.slice(0, 3).join(""),
    ).toBe("17 / 20");
    await act(async () => button(r, "Save").props.onClick());
    expect(onSave).toHaveBeenCalledWith("qwen3:8b", "Answer in French.");
    expect(text(r)).toContain("Saved");
  });

  it("disables Save when unchanged or too long and shows the counter", async () => {
    const r = await render();
    expect(button(r, "Save").props.disabled).toBe(true);
    await change(r, "x".repeat(21));
    expect(byTestId(r, "system-prompt-counter").props.className).toContain(
      "text-red",
    );
    expect(text(r)).toContain("too long");
    expect(button(r, "Save").props.disabled).toBe(true);
    await change(r, "x".repeat(20));
    expect(button(r, "Save").props.disabled).toBe(false);
  });

  it("marks models with a prompt (matching :latest) and offers Remove", async () => {
    const r = await render({
      prompts: [{ model: "llama3.2:latest", prompt: "Be terse.\nReally." }],
    });
    const options = r.root.findAllByType("option");
    expect(options[0].props.children).toContain("custom prompt");
    expect(options[1].props.children).not.toContain("custom prompt");
    expect(byTestId(r, "system-prompt-text").props.value).toBe(
      "Be terse.\nReally.",
    );
    expect(text(r)).toContain("Models with a custom prompt");
    await act(async () => button(r, "Remove").props.onClick());
    expect(onClear).toHaveBeenCalledWith("llama3.2");
    expect(onSave).not.toHaveBeenCalled();
  });

  it("clearing the text and saving removes via save with an empty prompt", async () => {
    const r = await render({
      prompts: [{ model: "llama3.2:latest", prompt: "Be terse." }],
    });
    await change(r, "   ");
    await act(async () => button(r, "Save").props.onClick());
    expect(onSave).toHaveBeenCalledWith("llama3.2", "");
    expect(text(r)).toContain("Removed");
  });

  it("Clear empties an unsaved draft without calling the server", async () => {
    const r = await render();
    await change(r, "draft");
    await act(async () => button(r, "Clear").props.onClick());
    expect(byTestId(r, "system-prompt-text").props.value).toBe("");
    expect(onClear).not.toHaveBeenCalled();
  });

  it("clicking a listed model selects it, including models not installed", async () => {
    const r = await render({
      prompts: [{ model: "gone-model:latest", prompt: "Hello there" }],
    });
    // not installed, but still reachable through the picker
    const values = r.root
      .findAllByType("option")
      .map((o) => o.props.value as string);
    expect(values).toContain("gone-model");
    const list = byTestId(r, "system-prompt-list");
    await act(async () => list.findByType("button").props.onClick());
    expect(byTestId(r, "system-prompt-model").props.value).toBe("gone-model");
    expect(byTestId(r, "system-prompt-text").props.value).toBe("Hello there");
  });

  it("shows the server error when saving fails", async () => {
    onSave.mockRejectedValue(new Error("boom"));
    const r = await render();
    await change(r, "hi");
    await act(async () => button(r, "Save").props.onClick());
    expect(text(r)).toContain("boom");
  });
});
