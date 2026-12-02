'use client';

// The single Gemini 4 Live model this recipe uses. The server also validates it.
// Live translation has its own quickstart (agora-gemini-4-live-translate-go).
export const DEMO_MODEL = 'gemini-4-live' as const;
export type DemoModel = typeof DEMO_MODEL;

// gemini-4-live thinking levels, sent as mllm.params.thinking_level. Leaving
// it unset omits the param so the model uses its default.
export const THINKING_LEVEL_OPTIONS = [
  { level: 'low', label: 'Low' },
  { level: 'medium', label: 'Medium' },
  { level: 'high', label: 'High' },
] as const;
export type ThinkingLevel = (typeof THINKING_LEVEL_OPTIONS)[number]['level'];

export function ModelChoice({ thinkingLevel, onThinkingLevelChange, disabled = false }: {
  thinkingLevel: ThinkingLevel | undefined;
  onThinkingLevelChange: (level: ThinkingLevel | undefined) => void;
  disabled?: boolean;
}) {
  return <div className="mt-6 w-full text-left">
    <span className="text-sm font-medium text-white">Gemini 4 Live</span>
    <p className="mt-2 text-xs text-muted-foreground">Voice assistant that greets you first. Pick a thinking level to trade latency for reasoning.</p>
    <div className="mt-5">
      <label htmlFor="thinking-level" className="text-sm font-medium text-white">Thinking level</label>
      <select id="thinking-level" value={thinkingLevel ?? ''} disabled={disabled}
        onChange={event => onThinkingLevelChange(event.target.value === '' ? undefined : event.target.value as ThinkingLevel)}
        className="mt-2 w-full rounded-lg border border-[#444] bg-[#101010] px-3 py-2 text-sm text-white disabled:opacity-60">
        <option value="">Default (not sent)</option>
        {THINKING_LEVEL_OPTIONS.map(option =>
          <option key={option.level} value={option.level}>{option.label}</option>)}
      </select>
    </div>
  </div>;
}
