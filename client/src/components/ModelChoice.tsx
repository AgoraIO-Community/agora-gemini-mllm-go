'use client';

import {
  type GeminiLiveModel,
  type GeminiThinkingLevel,
  MODEL_OPTIONS,
  THINKING_STOPS,
  getModelOption,
} from '@/lib/models';
import { ModelSelect } from './ModelSelect';

export function ModelChoice({ model, onModelChange, thinkingLevel, onThinkingLevelChange, disabled = false }: {
  model: GeminiLiveModel;
  onModelChange: (model: GeminiLiveModel) => void;
  thinkingLevel: GeminiThinkingLevel | undefined;
  onThinkingLevelChange: (level: GeminiThinkingLevel | undefined) => void;
  disabled?: boolean;
}) {
  const stopIndex = Math.max(0, THINKING_STOPS.findIndex(stop => stop.level === thinkingLevel));
  const stopLabel = THINKING_STOPS[stopIndex].label;

  return <div className="w-full text-left">
    <ModelSelect label="Model" options={MODEL_OPTIONS} value={model} onChange={onModelChange} disabled={disabled} />
    {getModelOption(model).supportsThinkingLevel ? <div className="mt-4" data-thinking-slider>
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
          <span key={stop.label} className={index === stopIndex ? 'font-bold text-white' : undefined}>{stop.label}</span>)}
      </div>
    </div> : null}
  </div>;
}
