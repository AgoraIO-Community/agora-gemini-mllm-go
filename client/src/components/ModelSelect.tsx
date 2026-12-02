'use client';

// ModelSelect: a custom popover listbox (not a native <select>) for picking a model.
//
// Dependencies: React and `cn` from '@/lib/utils' (clsx + tailwind-merge). No icon package.
// Tailwind / token assumptions (no globals.css additions needed):
//   - Tailwind v3 with the shadcn-style semantic colors `primary`, `muted-foreground`, `ring`.
//   - The card surface is near-black (#101010) with #444 control borders and white text;
//     if your card differs, adjust the arbitrary values `#101010`, `#1a1a1a` and `#444` below.
//   - The parent must not clip overflow, so the absolutely positioned menu can overlay content.
// Usage: <ModelSelect label="Model" options={[{ id, label, hint }]} value={id} onChange={setId} />

import { useEffect, useId, useRef, useState } from 'react';
import { cn } from '@/lib/utils';

export type ModelSelectOption<T extends string> = { id: T; label: string; hint?: string };

export function ModelSelect<T extends string>({
  label = 'Model',
  options,
  value,
  onChange,
  disabled = false,
}: {
  label?: string;
  options: ReadonlyArray<ModelSelectOption<T>>;
  value: T;
  onChange: (value: T) => void;
  disabled?: boolean;
}) {
  const uid = useId();
  const labelId = `${uid}-label`;
  const listId = `${uid}-list`;
  const optionId = (i: number) => `${uid}-option-${i}`;

  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  const typeahead = useRef({ text: '', timer: 0 });

  const selectedIndex = Math.max(0, options.findIndex(o => o.id === value));
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(selectedIndex);
  const selected = options[selectedIndex];

  const openMenu = () => {
    setActive(selectedIndex);
    setOpen(true);
  };
  const closeMenu = (restoreFocus: boolean) => {
    setOpen(false);
    if (restoreFocus) triggerRef.current?.focus();
  };
  const choose = (index: number) => {
    onChange(options[index].id);
    closeMenu(true);
  };

  // Move focus into the listbox when it opens so it receives the keyboard events.
  useEffect(() => {
    if (open) listRef.current?.focus();
  }, [open]);

  // Click or touch outside closes the menu.
  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false);
    };
    document.addEventListener('pointerdown', onPointerDown);
    return () => document.removeEventListener('pointerdown', onPointerDown);
  }, [open]);

  useEffect(() => {
    if (disabled) setOpen(false);
  }, [disabled]);

  useEffect(() => () => window.clearTimeout(typeahead.current.timer), []);

  const onListKeyDown = (event: React.KeyboardEvent) => {
    const last = options.length - 1;
    switch (event.key) {
      case 'ArrowDown':
        setActive(i => Math.min(i + 1, last));
        break;
      case 'ArrowUp':
        setActive(i => Math.max(i - 1, 0));
        break;
      case 'Home':
        setActive(0);
        break;
      case 'End':
        setActive(last);
        break;
      case 'Enter':
      case ' ':
        if (event.key === ' ' && typeahead.current.text) return;
        choose(active);
        break;
      case 'Escape':
        closeMenu(true);
        break;
      case 'Tab':
        setOpen(false);
        return;
      default: {
        if (event.key.length !== 1 || event.ctrlKey || event.metaKey || event.altKey) return;
        const t = typeahead.current;
        window.clearTimeout(t.timer);
        t.text += event.key.toLowerCase();
        t.timer = window.setTimeout(() => { t.text = ''; }, 600);
        const from = t.text.length > 1 ? active : active + 1;
        for (let n = 0; n < options.length; n++) {
          const i = (from + n) % options.length;
          if (options[i].label.toLowerCase().startsWith(t.text)) {
            setActive(i);
            break;
          }
        }
      }
    }
    event.preventDefault();
  };

  return <div ref={rootRef} className="relative mt-6 w-full text-left">
    <span id={labelId} className="text-sm font-medium text-white">{label}</span>
    <button ref={triggerRef} type="button" disabled={disabled}
      aria-haspopup="listbox" aria-expanded={open} aria-labelledby={`${labelId} ${uid}-value`}
      aria-controls={open ? listId : undefined}
      onClick={() => (open ? closeMenu(false) : openMenu())}
      onKeyDown={event => {
        if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
          event.preventDefault();
          if (!open) openMenu();
        }
      }}
      className={cn(
        'mt-2 flex h-10 w-full items-center justify-between gap-2 rounded-lg border border-[#444] bg-[#101010] px-3 text-left text-sm text-white transition-colors',
        'hover:border-white/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-[#101010]',
        'disabled:pointer-events-none disabled:opacity-50',
      )}>
      <span id={`${uid}-value`} className="truncate">{selected.label}</span>
      <svg aria-hidden="true" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="2"
        strokeLinecap="round" strokeLinejoin="round"
        className={cn('h-4 w-4 shrink-0 text-muted-foreground transition-transform duration-150', open && 'rotate-180')}>
        <path d="M5 7.5l5 5 5-5" />
      </svg>
    </button>

    {open && <ul ref={listRef} id={listId} role="listbox" tabIndex={-1}
      aria-labelledby={labelId} aria-activedescendant={optionId(active)}
      onKeyDown={onListKeyDown}
      onBlur={event => {
        if (!rootRef.current?.contains(event.relatedTarget as Node | null)) setOpen(false);
      }}
      className="absolute left-0 top-full z-20 mt-1 w-full overflow-hidden rounded-lg border border-[#444] bg-[#1a1a1a] p-1 shadow-[0_10px_24px_rgba(0,0,0,0.5)] focus:outline-none">
      {options.map((option, i) => {
        const isSelected = i === selectedIndex;
        return <li key={option.id} id={optionId(i)} role="option" aria-selected={isSelected}
          onPointerMove={() => setActive(i)}
          onClick={() => choose(i)}
          className={cn(
            'flex cursor-pointer items-center justify-between gap-2 rounded-md px-3 py-2 text-left',
            i === active && 'bg-white/10',
          )}>
          <span className="min-w-0">
            <span className={cn('block truncate text-sm font-medium', isSelected ? 'text-primary' : 'text-white')}>
              {option.label}
            </span>
            {option.hint && <span className="block text-xs leading-4 text-muted-foreground">{option.hint}</span>}
          </span>
          {isSelected && <svg aria-hidden="true" viewBox="0 0 20 20" fill="none" stroke="currentColor"
            strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-4 w-4 shrink-0 text-primary">
            <path d="M4 10.5l4 4 8-9" />
          </svg>}
        </li>;
      })}
    </ul>}
  </div>;
}
