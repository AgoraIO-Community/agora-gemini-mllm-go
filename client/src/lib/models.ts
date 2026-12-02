// Model catalog for the pre-call picker. Ids match what the server accepts in the
// start request's model field. To change the default or drop an option, edit here.
export type GeminiLiveModel =
  | 'gemini-4-live'
  | 'models/gemini-3.8-live'
  | 'models/gemini-3.8-live-extended-thinking'

export type GeminiThinkingLevel = 'low' | 'medium' | 'high'

export const DEFAULT_MODEL: GeminiLiveModel = 'gemini-4-live'

export interface ModelOption {
  id: GeminiLiveModel
  label: string
  description: string
  // The thinking level select is shown only when this is true. The server returns
  // 400 for a thinking level on a model that does not support it.
  supportsThinkingLevel: boolean
}

// Order here is the order in the picker.
export const MODEL_OPTIONS: readonly ModelOption[] = [
  { id: 'gemini-4-live', label: 'Gemini 4 Live', description: 'Default. Greets you first, optional thinking level.', supportsThinkingLevel: true },
  { id: 'models/gemini-3.8-live', label: 'Gemini 3.8 Live', description: 'The original 3.8 model, no thinking level.', supportsThinkingLevel: false },
  { id: 'models/gemini-3.8-live-extended-thinking', label: 'Gemini 3.8 Live Extended Thinking', description: '3.8 with a thinking level.', supportsThinkingLevel: true },
]

export const THINKING_LEVEL_OPTIONS: readonly { level: GeminiThinkingLevel; label: string }[] = [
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
