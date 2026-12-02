'use client';

import {
  type GeminiLiveModel,
  type GeminiThinkingLevel,
  MODEL_OPTIONS,
  THINKING_LEVEL_OPTIONS,
  getModelOption,
} from '@/lib/models';

export function ModelChoice({ model, onModelChange, thinkingLevel, onThinkingLevelChange, disabled = false }: {
  model: GeminiLiveModel;
  onModelChange: (model: GeminiLiveModel) => void;
  thinkingLevel: GeminiThinkingLevel | undefined;
  onThinkingLevelChange: (level: GeminiThinkingLevel | undefined) => void;
  disabled?: boolean;
}) {
  const selected = getModelOption(model);
  return <div className="mt-6 w-full text-left">
    <span id="model-label" className="text-sm font-medium text-white">Model</span>
    <div role="radiogroup" aria-labelledby="model-label" className="mt-2 flex flex-col gap-2">
      {MODEL_OPTIONS.map(option => {
        const active = option.id === model;
        return <button key={option.id} type="button" role="radio" aria-checked={active} disabled={disabled}
          data-model-option={option.id}
          onClick={() => onModelChange(option.id)}
          className={`w-full rounded-lg border px-3 py-2 text-left text-sm transition-colors disabled:opacity-60 ${
            active ? 'border-primary bg-primary/10 text-white' : 'border-[#444] bg-[#101010] text-muted-foreground hover:border-white'}`}>
          {option.label}
        </button>;
      })}
    </div>
    <p className="mt-2 text-xs text-muted-foreground">{selected.description}</p>
    {selected.supportsThinkingLevel ? <div className="mt-4">
      <label htmlFor="thinking-level" className="text-sm font-medium text-white">Thinking level</label>
      <select id="thinking-level" value={thinkingLevel ?? ''} disabled={disabled}
        onChange={event => onThinkingLevelChange(event.target.value === '' ? undefined : event.target.value as GeminiThinkingLevel)}
        className="mt-2 w-full rounded-lg border border-[#444] bg-[#101010] px-3 py-2 text-sm text-white disabled:opacity-60">
        <option value="">Default (not sent)</option>
        {THINKING_LEVEL_OPTIONS.map(option =>
          <option key={option.level} value={option.level}>{option.label}</option>)}
      </select>
    </div> : null}
  </div>;
}
