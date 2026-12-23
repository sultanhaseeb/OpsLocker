import { Check, ChevronDown } from "lucide-react";
import { useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";

interface Option<T> { value: T; label: string; count?: number }

/** A menu in the app's own style. The focus stays on the button while it is open. */
export function Select<T extends string | number>({ label, value, options, onChange, small, on }: {
  label: string; value: T; options: Option<T>[]; onChange: (v: T) => void;
  small?: boolean; // as wide as its text, for the row of filters
  on?: boolean; // marks a filter that is in use
}) {
  const id = useId();
  const button = useRef<HTMLButtonElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [at, setAt] = useState(0);
  const [place, setPlace] = useState({ left: 0, top: 0, width: 0 });
  const typed = useRef({ text: "", time: 0 });
  const current = options.findIndex((o) => o.value === value);

  function show() {
    setAt(Math.max(0, current));
    setOpen(true);
    button.current?.focus(); // a click does not do this in WebKit
  }
  function choose(i: number) {
    setOpen(false);
    if (options[i] && options[i].value !== value) onChange(options[i].value);
  }

  // The list is fixed to the window, so that nothing around the button cuts it off.
  useLayoutEffect(() => {
    if (!open) return;
    const b = button.current!.getBoundingClientRect();
    const l = list.current!.getBoundingClientRect();
    const below = b.bottom + 6 + l.height <= innerHeight - 8;
    setPlace({
      left: Math.max(8, Math.min(b.left, innerWidth - Math.max(l.width, b.width) - 8)),
      top: below ? b.bottom + 6 : Math.max(8, b.top - 6 - l.height),
      width: b.width,
    });
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const outside = (e: Event) => {
      const t = e.target as Node;
      if (!button.current?.contains(t) && !list.current?.contains(t)) setOpen(false);
    };
    const close = () => setOpen(false);
    addEventListener("pointerdown", outside, true);
    addEventListener("scroll", outside, true);
    addEventListener("resize", close);
    addEventListener("blur", close);
    return () => {
      removeEventListener("pointerdown", outside, true);
      removeEventListener("scroll", outside, true);
      removeEventListener("resize", close);
      removeEventListener("blur", close);
    };
  }, [open]);

  useEffect(() => {
    if (open) list.current?.children[at]?.scrollIntoView({ block: "nearest" });
  }, [open, at]);

  function key(e: KeyboardEvent) {
    if (e.metaKey || e.ctrlKey || e.altKey) return;
    if (!open) {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); show(); }
      return;
    }
    if (e.key === "Tab") return setOpen(false);
    const last = options.length - 1;
    const now = Date.now();
    const typing = now - typed.current.time < 700 && typed.current.text !== "";
    if (e.key === "Escape") setOpen(false);
    else if (e.key === "Enter" || (e.key === " " && !typing)) choose(at);
    else if (e.key === "ArrowDown") setAt(Math.min(last, at + 1));
    else if (e.key === "ArrowUp") setAt(Math.max(0, at - 1));
    else if (e.key === "Home") setAt(0);
    else if (e.key === "End") setAt(last);
    else if (e.key.length === 1) {
      typed.current = { text: (typing ? typed.current.text : "") + e.key.toLowerCase(), time: now };
      const i = options.findIndex((o) => o.label.toLowerCase().startsWith(typed.current.text));
      if (i >= 0) setAt(i);
    } else return;
    e.preventDefault(); // Escape must not close the dialog around it
    e.stopPropagation();
  }

  return (
    <>
      <button ref={button} type="button" role="combobox" aria-label={label} aria-haspopup="listbox" aria-expanded={open} aria-controls={open ? id : undefined}
        aria-activedescendant={open ? `${id}-${at}` : undefined} onClick={() => (open ? setOpen(false) : show())} onKeyDown={key} onBlur={() => setOpen(false)}
        className={`inline-flex min-w-0 items-center gap-2 border text-left ${small ? "h-[30px] max-w-[220px] shrink-0 rounded-[6px] pl-[10px] pr-2" : "h-[38px] w-full rounded-[7px] bg-surface pl-3 pr-[10px]"} ${on ? "border-ink bg-chosen font-medium text-ink" : `border-edge hover:bg-hover ${small ? "text-mid" : "text-ink"} ${open ? "bg-hover" : ""}`}`}>
        <span className="min-w-0 flex-1 truncate">{options[current]?.label}</span>
        <ChevronDown size={14} aria-hidden="true" className={`shrink-0 text-soft transition-transform motion-reduce:transition-none ${open ? "rotate-180" : ""}`} />
      </button>
      {open && (
        <div ref={list} id={id} role="listbox" aria-label={label} style={{ left: place.left, top: place.top, minWidth: Math.max(place.width, small ? 200 : 0) }}
          onPointerDown={(e) => e.preventDefault()} // keeps the focus on the button
          className="fixed z-50 max-h-[300px] max-w-[320px] overflow-y-auto rounded-[9px] border border-line bg-surface p-1 font-normal shadow-[0_10px_30px_rgb(20_23_31/0.16),0_2px_6px_rgb(20_23_31/0.08)]">
          {options.map((o, i) => (
            <div key={o.value} id={`${id}-${i}`} role="option" aria-selected={i === current} onPointerMove={() => setAt(i)} onClick={() => choose(i)}
              className={`flex h-[34px] items-center gap-2 rounded-[6px] pl-2 pr-[10px] text-ink ${i === at ? "bg-chosen" : ""}`}>
              <Check size={15} aria-hidden="true" className={`shrink-0 text-link ${i === current ? "" : "invisible"}`} />
              <span className={`min-w-0 flex-1 truncate ${i === current ? "font-medium" : ""}`}>{o.label}</span>
              {o.count !== undefined && <span className="shrink-0 pl-4 tabular-nums text-soft">{o.count}</span>}
            </div>
          ))}
        </div>
      )}
    </>
  );
}
