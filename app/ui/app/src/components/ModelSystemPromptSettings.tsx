import { useState } from "react";
import clsx from "clsx";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ChatBubbleBottomCenterTextIcon,
  ChevronUpDownIcon,
} from "@heroicons/react/20/solid";
import { Button } from "@/components/ui/button";
import { Description, Field, Label } from "@/components/ui/fieldset";
import { Text } from "@/components/ui/text";
import { normalizeModelName } from "@/lib/modelName";
import type { ModelSystemPromptsResponse } from "@/gotypes";
import {
  deleteModelSystemPrompt,
  getModels,
  getModelSystemPrompts,
  setModelSystemPrompt,
} from "@/api";

const DEFAULT_MAX_LENGTH = 4000;

export interface PromptEntry {
  model: string;
  prompt: string;
}

export interface ModelSystemPromptSettingsViewProps {
  /** Installed (non-cloud) model names; undefined while loading. */
  models: string[] | undefined;
  /** True when the model list could not be loaded (server unreachable). */
  modelsError: boolean;
  prompts: PromptEntry[];
  maxLength?: number;
  onSave: (model: string, prompt: string) => Promise<void>;
  onClear: (model: string) => Promise<void>;
  onRetry?: () => void;
}

const selectClasses = clsx(
  "block w-full appearance-none rounded-lg border border-zinc-950/10 bg-transparent py-1.5 pl-3 pr-9 text-sm/6 text-zinc-950",
  "hover:border-zinc-950/20 focus:outline-hidden focus:ring-2 focus:ring-blue-500",
  "dark:border-white/10 dark:bg-white/5 dark:text-white dark:hover:border-white/20 dark:scheme-dark",
  "disabled:opacity-50",
);

const textareaClasses = clsx(
  "block w-full select-text resize-y rounded-lg border border-zinc-950/10 bg-transparent px-3 py-2 text-sm/6 text-zinc-950",
  "placeholder:text-zinc-500 hover:border-zinc-950/20 focus:outline-hidden focus:ring-2 focus:ring-blue-500",
  "dark:border-white/10 dark:bg-white/5 dark:text-white dark:placeholder:text-zinc-400 dark:hover:border-white/20 dark:scheme-dark",
  "disabled:opacity-50",
);

function firstLine(text: string): string {
  return text.split("\n").find((l) => l.trim() !== "") ?? "";
}

export function ModelSystemPromptSettingsView({
  models,
  modelsError,
  prompts,
  maxLength = DEFAULT_MAX_LENGTH,
  onSave,
  onClear,
  onRetry,
}: ModelSystemPromptSettingsViewProps) {
  const [picked, setPicked] = useState<string | null>(null);
  // drafts keep unsaved edits per model so switching models does not lose them
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const saved = new Map(prompts.map((p) => [normalizeModelName(p.model), p]));
  // Show prompts for models that are not in the installed list too, so they
  // can always be found and removed.
  const installed = models ?? [];
  const installedKeys = new Set(installed.map(normalizeModelName));
  const options = [
    ...installed,
    ...prompts
      .filter((p) => !installedKeys.has(normalizeModelName(p.model)))
      .map((p) => p.model.replace(/:latest$/, "")),
  ];

  const selected = picked ?? options[0] ?? "";
  const selectedKey = normalizeModelName(selected);
  const savedPrompt = saved.get(selectedKey)?.prompt ?? "";
  const draft = drafts[selectedKey] ?? savedPrompt;
  const trimmed = draft.trim();
  const length = Array.from(draft.trim()).length;
  const tooLong = length > maxLength;
  const dirty = trimmed !== savedPrompt;

  const setDraft = (value: string) => {
    setDrafts((d) => ({ ...d, [selectedKey]: value }));
    setNotice(null);
    setError(null);
  };

  const select = (model: string) => {
    setPicked(model);
    setNotice(null);
    setError(null);
  };

  const run = async (action: () => Promise<void>, message: string) => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await action();
      setDrafts((d) => {
        const next = { ...d };
        delete next[selectedKey];
        return next;
      });
      setNotice(message);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Something went wrong");
    } finally {
      setBusy(false);
    }
  };

  const save = () =>
    run(() => onSave(selected, trimmed), trimmed === "" ? "Removed" : "Saved");
  const clear = () => run(() => onClear(selected), "Removed");

  const loading = models === undefined && !modelsError;
  const empty = !loading && options.length === 0;

  return (
    <Field>
      <div className="flex items-start space-x-3">
        <ChatBubbleBottomCenterTextIcon className="mt-1 h-5 w-5 flex-shrink-0 text-black dark:text-neutral-100" />
        <div className="w-full min-w-0">
          <Label>Custom system prompt</Label>
          <Description>
            Add your own instructions to a model&apos;s system prompt. They are
            added to the model&apos;s built-in prompt and apply to new messages
            in every chat with that model. Cloud models are not supported.
          </Description>

          {modelsError && (
            <div
              role="alert"
              className="mt-3 flex items-center justify-between gap-3 rounded-lg border border-red-200 bg-red-50 p-3 dark:border-red-800 dark:bg-red-900/20"
            >
              <Text className="text-sm text-red-600 dark:text-red-400">
                Can&apos;t reach Ollama to list your models.
                {options.length > 0
                  ? " Models with saved prompts are still shown."
                  : ""}
              </Text>
              {onRetry && (
                <Button
                  type="button"
                  color="white"
                  className="px-2 text-sm"
                  onClick={onRetry}
                >
                  Retry
                </Button>
              )}
            </div>
          )}

          {loading && (
            <p className="mt-3 text-xs text-zinc-500 dark:text-zinc-400">
              Loading models…
            </p>
          )}

          {empty && !modelsError && (
            <p
              className="mt-3 text-xs text-zinc-500 dark:text-zinc-400"
              data-testid="system-prompt-empty"
            >
              No models installed yet. Download a model from a chat to add a
              custom system prompt for it.
            </p>
          )}

          {options.length > 0 && (
            <div className="mt-3 space-y-3">
              <div className="relative">
                <select
                  aria-label="Model"
                  data-testid="system-prompt-model"
                  className={selectClasses}
                  value={selected}
                  disabled={busy}
                  onChange={(e) => select(e.target.value)}
                >
                  {options.map((m) => (
                    <option key={m} value={m}>
                      {saved.has(normalizeModelName(m))
                        ? `${m}  • custom prompt`
                        : m}
                    </option>
                  ))}
                </select>
                <ChevronUpDownIcon
                  aria-hidden="true"
                  className="pointer-events-none absolute right-2 top-1/2 h-5 w-5 -translate-y-1/2 text-zinc-500 dark:text-zinc-400"
                />
              </div>

              <textarea
                aria-label={`System prompt for ${selected}`}
                data-testid="system-prompt-text"
                className={textareaClasses}
                rows={5}
                value={draft}
                disabled={busy}
                placeholder="e.g. Always answer in French. Keep replies under three sentences."
                onChange={(e) => setDraft(e.target.value)}
              />

              <div className="flex flex-wrap items-center justify-between gap-2">
                <span
                  data-testid="system-prompt-counter"
                  className={clsx(
                    "text-xs",
                    tooLong
                      ? "text-red-600 dark:text-red-400"
                      : "text-zinc-500 dark:text-zinc-400",
                  )}
                >
                  {length} / {maxLength}
                  {tooLong ? " – too long" : ""}
                </span>
                <div className="flex items-center gap-2">
                  {notice && (
                    <span
                      role="status"
                      className="text-xs text-green-700 dark:text-green-400"
                    >
                      {notice}
                    </span>
                  )}
                  <Button
                    type="button"
                    color="white"
                    className="px-3 text-sm"
                    disabled={busy || (savedPrompt === "" && draft === "")}
                    onClick={() => {
                      if (savedPrompt === "") {
                        setDraft("");
                      } else {
                        void clear();
                      }
                    }}
                  >
                    {savedPrompt === "" ? "Clear" : "Remove"}
                  </Button>
                  <Button
                    type="button"
                    color="dark/zinc"
                    className="px-3 text-sm"
                    disabled={busy || tooLong || !dirty}
                    onClick={() => void save()}
                  >
                    Save
                  </Button>
                </div>
              </div>
              {error && (
                <p
                  role="alert"
                  className="text-xs text-red-600 dark:text-red-400"
                >
                  {error}
                </p>
              )}
            </div>
          )}

          {prompts.length > 0 && (
            <div className="mt-4 border-t border-neutral-200 pt-3 dark:border-neutral-700">
              <p className="text-xs font-medium uppercase tracking-wider text-zinc-500 dark:text-zinc-400">
                Models with a custom prompt
              </p>
              <ul className="mt-2 space-y-1" data-testid="system-prompt-list">
                {prompts.map((p) => (
                  <li key={p.model}>
                    <button
                      type="button"
                      className="grid w-full grid-cols-[minmax(0,2fr)_minmax(0,3fr)] items-baseline gap-3 rounded-md px-2 py-1 text-left hover:bg-zinc-950/5 dark:hover:bg-white/10"
                      onClick={() => select(p.model.replace(/:latest$/, ""))}
                    >
                      <span className="truncate text-sm font-medium text-zinc-950 dark:text-white">
                        {p.model.replace(/:latest$/, "")}
                      </span>
                      <span className="truncate text-right text-xs text-zinc-500 dark:text-zinc-400">
                        {firstLine(p.prompt)}
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      </div>
    </Field>
  );
}

const PROMPTS_KEY = ["model-system-prompts"];

export function ModelSystemPromptSettings() {
  const queryClient = useQueryClient();

  const modelsQuery = useQuery({
    queryKey: ["model-system-prompt-models"],
    queryFn: async () =>
      (await getModels()).filter((m) => !m.isCloud()).map((m) => m.model),
    retry: false,
    refetchOnWindowFocus: true,
  });
  const promptsQuery = useQuery({
    queryKey: PROMPTS_KEY,
    queryFn: getModelSystemPrompts,
    retry: false,
  });

  const store = (resp: ModelSystemPromptsResponse) => {
    queryClient.setQueryData(PROMPTS_KEY, resp);
  };

  return (
    <ModelSystemPromptSettingsView
      models={modelsQuery.data}
      modelsError={modelsQuery.isError}
      prompts={promptsQuery.data?.prompts ?? []}
      maxLength={promptsQuery.data?.maxLength}
      onSave={async (model, prompt) =>
        store(await setModelSystemPrompt(model, prompt))
      }
      onClear={async (model) => store(await deleteModelSystemPrompt(model))}
      onRetry={() => void modelsQuery.refetch()}
    />
  );
}
