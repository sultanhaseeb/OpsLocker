import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { Select } from "./Select";

export function Dialog({ title, onClose, children, wide }: { title: string; onClose: () => void; children: ReactNode; wide?: boolean }) {
  const ref = useRef<HTMLDialogElement>(null);
  // A layout effect closes the dialog while it is still on the page, so the focus goes back to where it was.
  useLayoutEffect(() => {
    const d = ref.current!;
    d.showModal(); // this moves the focus, so set it afterwards
    d.querySelector<HTMLElement>("[data-focus]")?.focus();
    return () => d.close();
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={title}
      onCancel={(e) => (e.preventDefault(), onClose())}
      className={`max-h-[94vh] overflow-y-auto rounded-[10px] border border-line bg-surface p-0 shadow-[0_16px_48px_rgb(20_23_31/0.24)] ${wide ? "w-[600px]" : "w-[480px]"} max-w-[94vw]`}
    >
      <h2 className="break-words px-6 pt-5 text-[18px] font-semibold leading-[26px]">{title}</h2>
      {children}
    </dialog>
  );
}

/** The buttons at the end of a dialog. They stay in view while it scrolls. */
export const Footer = ({ children }: { children: ReactNode }) => (
  <div className="sticky bottom-0 flex flex-wrap items-center justify-end gap-[10px] border-t border-line bg-surface px-6 py-[14px]">{children}</div>
);

export function Field({ label, hint, children }: { label: ReactNode; hint?: string; children: ReactNode }) {
  return (
    <label className="block min-w-0">
      <span className="mb-[6px] block font-medium">{label}</span>
      {children}
      {hint && <span className="mt-[6px] block text-[13px] text-soft">{hint}</span>}
    </label>
  );
}

export function Choice<T extends string>({ label, value, options, onChange, wide }: {
  label: string; value: T; options: { value: T; label: string }[]; onChange: (v: T) => void; wide?: boolean;
}) {
  return (
    <div role="radiogroup" aria-label={label} className={`${wide ? "flex" : "inline-flex"} h-[38px] shrink-0 overflow-hidden rounded-[7px] border border-edge`}>
      {options.map((o, i) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={o.value === value}
          onClick={() => onChange(o.value)}
          className={`px-[14px] focus-visible:-outline-offset-2 ${wide ? "flex-1" : ""} ${i ? "border-l border-edge" : ""} ${o.value === value ? "bg-chosen font-medium text-ink" : "text-mid hover:bg-hover"}`}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

const CUSTOM = -1;

/** A choice of minutes or days, with a box for any other number. */
export function Amount({ label, unit, value, choices, name, max, onChange }: {
  label: string; unit: "minutes" | "days"; value: string; choices: number[]; name: (n: number) => string; max: number; onChange: (v: string) => void;
}) {
  const [custom, setCustom] = useState(!choices.includes(Number(value)));
  return (
    <div className="min-w-0">
      <span className="mb-[6px] block font-medium">{label}</span>
      <Select label={label} value={custom ? CUSTOM : Number(value)} onChange={(n) => { setCustom(n === CUSTOM); if (n !== CUSTOM) onChange(String(n)); }}
        options={[...choices.map((n) => ({ value: n, label: name(n) })), { value: CUSTOM, label: "Custom" }]} />
      {custom && (
        <label className="mt-2 flex items-center gap-2">
          <input className="field !w-[92px]" type="number" min={1} max={max} required autoFocus value={value} aria-label={`${label}, in ${unit}`} onChange={(e) => onChange(e.target.value)} />
          {unit}
        </label>
      )}
    </div>
  );
}

export const Problem = ({ children }: { children: ReactNode }) =>
  children ? <p role="alert" className="selectable font-medium text-danger">{children}</p> : null;

export const Logo = ({ size }: { size: number }) => (
  <svg aria-hidden="true" width={size} height={size} viewBox="0 0 26 26" className="shrink-0">
    <rect width="26" height="26" rx="6" fill="var(--ink)" />
    <path d="M13 7a3.4 3.4 0 0 0-1.7 6.3L10.2 19h5.6l-1.1-5.7A3.4 3.4 0 0 0 13 7z" fill="var(--surface)" />
  </svg>
);
