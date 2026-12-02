'use client';

import type { KeyboardEvent } from 'react';

import {
  type GeminiLiveModel,
  type GeminiThinkingLevel,
  MODEL_OPTIONS,
  THINKING_STOPS,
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
  const stopIndex = Math.max(0, THINKING_STOPS.findIndex(stop => stop.level === thinkingLevel));
  const stopLabel = THINKING_STOPS[stopIndex].label;

  // Radiogroup keyboard support: arrows move the selection, only the checked radio is tabbable.
  const onRadioKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = event.key === 'ArrowRight' || event.key === 'ArrowDown' ? 1
      : event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 0;
    if (!step || disabled) return;
    event.preventDefault();
    const index = MODEL_OPTIONS.findIndex(option => option.id === model);
    const next = MODEL_OPTIONS[(index + step + MODEL_OPTIONS.length) % MODEL_OPTIONS.length];
    onModelChange(next.id);
    event.currentTarget.querySelector<HTMLElement>(`[data-model-option="${next.id}"]`)?.focus();
  };

  return <div className="mt-6 w-full text-left">
    <span id="model-label" className="text-sm font-medium text-white">Model</span>
    <div role="radiogroup" aria-labelledby="model-label" onKeyDown={onRadioKeyDown}
      className="mt-2 grid grid-cols-3 gap-1 rounded-lg border border-[#444] bg-[#101010] p-1">
      {MODEL_OPTIONS.map(option => {
        const active = option.id === model;
        return <button key={option.id} type="button" role="radio" aria-checked={active} disabled={disabled}
          aria-label={option.label} tabIndex={active ? 0 : -1}
          data-model-option={option.id}
          onClick={() => onModelChange(option.id)}
          className={`rounded-md px-2 py-2 text-center text-xs font-medium leading-4 transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-60 ${
            active ? 'bg-primary text-black' : 'text-muted-foreground hover:text-white'}`}>
          {option.shortLabel}
        </button>;
      })}
    </div>
    <p className="mt-2 text-xs text-muted-foreground">{selected.description}</p>
    {selected.supportsThinkingLevel ? <div className="mt-4" data-thinking-slider>
      <div className="flex items-baseline justify-between">
        <label htmlFor="thinking-level" className="text-sm font-medium text-white">Thinking level</label>
        <span className="text-xs font-medium text-primary" aria-hidden="true">{stopLabel}</span>
      </div>
      <input id="thinking-level" type="range" className="step-slider mt-3"
        min={0} max={THINKING_STOPS.length - 1} step={1} value={stopIndex} disabled={disabled}
        aria-valuetext={stopLabel === 'Default' ? 'Default, no thinking level sent' : stopLabel}
        style={{ '--stop-fill': `${(stopIndex / (THINKING_STOPS.length - 1)) * 100}%` } as React.CSSProperties}
        onChange={event => onThinkingLevelChange(THINKING_STOPS[Number(event.target.value)].level)} />
      <div className="mt-1 flex justify-between text-xs text-muted-foreground" aria-hidden="true">
        {THINKING_STOPS.map((stop, index) =>
          <span key={stop.label} className={index === stopIndex ? 'text-white' : undefined}>{stop.label}</span>)}
      </div>
    </div> : null}
  </div>;
}
