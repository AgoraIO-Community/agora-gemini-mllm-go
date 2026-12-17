// Model catalog for the pre-call dropdown. Ids match what the server accepts in the
// start request's model field. To change the default or drop an option, edit here.
export type GeminiLiveModel =
  | 'models/gemini-live-duplex-1'
  | 'models/gemini-live-1'
  | 'gemini-4-live'
  | 'models/gemini-3.8-live'
  | 'models/gemini-3.8-live-extended-thinking'

export type GeminiThinkingLevel = 'low' | 'medium' | 'high'

export const DEFAULT_MODEL: GeminiLiveModel = 'models/gemini-live-duplex-1'

export interface ModelOption {
  id: GeminiLiveModel
  label: string
  // Muted second line under the name in the dropdown.
  hint: string
  // The thinking level slider is shown only when this is true. The server returns
  // 400 for a thinking level on a model that does not support it.
  supportsThinkingLevel: boolean
}

// Order here is the order in the dropdown.
export const MODEL_OPTIONS: readonly ModelOption[] = [
  { id: 'models/gemini-live-duplex-1', label: 'Gemini Live Duplex 1', hint: 'Default · English only · thinking level optional', supportsThinkingLevel: true },
  { id: 'models/gemini-live-1', label: 'Gemini Live 1', hint: 'Thinking level optional', supportsThinkingLevel: true },
  { id: 'gemini-4-live', label: 'Gemini 4 Live', hint: 'Thinking level optional', supportsThinkingLevel: true },
  { id: 'models/gemini-3.8-live', label: 'Gemini 3.8 Live', hint: 'Previous generation', supportsThinkingLevel: false },
  { id: 'models/gemini-3.8-live-extended-thinking', label: 'Gemini 3.8 Extended Thinking', hint: 'Previous generation · thinking level optional', supportsThinkingLevel: true },
]

// Slider stops in order. `level: undefined` is "Default": no thinking level is sent.
export const THINKING_STOPS: readonly { level: GeminiThinkingLevel | undefined; label: string }[] = [
  { level: undefined, label: 'Default' },
  { level: 'low', label: 'Low' },
  { level: 'medium', label: 'Medium' },
  { level: 'high', label: 'High' },
]

export function getModelOption(id: GeminiLiveModel): ModelOption {
  return MODEL_OPTIONS.find(option => option.id === id) ?? MODEL_OPTIONS[0]
}

export function modelLabel(id: GeminiLiveModel | undefined): string {
  return getModelOption(id ?? DEFAULT_MODEL).label
}

// Start-request options for the selected model. A thinking level is only included
// when one is set and the model supports it, so plain 3.8 never sends one.
export function buildStartOptions(model: GeminiLiveModel, thinkingLevel: GeminiThinkingLevel | undefined) {
  const withLevel = thinkingLevel !== undefined && getModelOption(model).supportsThinkingLevel
  return { model, ...(withLevel ? { thinkingLevel } : {}) }
}
