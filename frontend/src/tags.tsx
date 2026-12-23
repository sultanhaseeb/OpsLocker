import { X } from "lucide-react";
import { useState } from "react";

const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();

/** Adds what the user typed, such as "Zurich, ArgoCD", to the tags. */
export function withText(tags: string[], text: string): string[] {
  const out = [...tags];
  for (const t of text.split(",").map((x) => x.trim())) if (t && !out.some((x) => same(x, t))) out.push(t);
  return out;
}

export function TagInput({ tags, text, known, onChange }: {
  tags: string[]; text: string; known: string[]; onChange: (tags: string[], text: string) => void;
}) {
  const [active, setActive] = useState(false);
  const ideas = known.filter((k) => !tags.some((t) => same(t, k)) && k.toLowerCase().includes(text.trim().toLowerCase())).slice(0, 8);
  return (
    <div>
      <label className="mb-[6px] block font-medium" htmlFor="tags">Tags</label>
      <div className={`flex min-h-[38px] flex-wrap items-center gap-[6px] rounded-[7px] border border-edge px-[6px] py-[5px] ${active ? "outline-2 -outline-offset-1 outline-link" : ""}`}>
        {tags.map((t) => (
          <span key={t} className="inline-flex max-w-full items-center rounded-[5px] bg-chosen pl-2 font-medium">
            <span className="truncate">{t}</span>
            <button type="button" aria-label={`Remove ${t}`} title="Remove" className="px-[6px] py-[6px] text-soft hover:text-ink" onClick={() => onChange(tags.filter((x) => x !== t), text)}><X size={12} /></button>
          </span>
        ))}
        <input id="tags" className="h-[26px] min-w-[120px] flex-1 bg-transparent px-[6px] !outline-none placeholder:text-soft" autoComplete="off" spellCheck={false}
          placeholder={tags.length ? "" : "Zurich, ArgoCD"} value={text}
          onChange={(e) => { const v = e.target.value; if (v.includes(",")) onChange(withText(tags, v), ""); else onChange(tags, v); }}
          onKeyDown={(e) => {
            if (e.key === "Enter" && text.trim()) { e.preventDefault(); onChange(withText(tags, text), ""); }
            if (e.key === "Backspace" && !text && tags.length) onChange(tags.slice(0, -1), "");
          }}
          onFocus={() => setActive(true)} onBlur={() => { setActive(false); if (text.trim()) onChange(withText(tags, text), ""); }} />
      </div>
      {ideas.length > 0 ? (
        <p className="mt-[6px] text-[13px] text-soft">Used before:{" "}
          {/* Keep the focus in the box, so that a half-typed tag is not added too. */}
          {ideas.map((t, i) => <span key={t}>{i > 0 && ", "}<button type="button" className="text-link hover:underline" onMouseDown={(e) => e.preventDefault()} onClick={() => onChange(withText(tags, t), "")}>{t}</button></span>)}
        </p>
      ) : <p className="mt-[6px] text-[13px] text-soft">Press Enter or a comma after each one.</p>}
    </div>
  );
}

/** Buttons that narrow the list. An item has to have all the chosen tags. */
export function TagFilter({ tags, chosen, onChange }: { tags: { name: string; count: number }[]; chosen: string[]; onChange: (chosen: string[]) => void }) {
  return (
    <div role="group" aria-label="Tags" className="flex min-w-0 flex-wrap items-center gap-[6px]">
      {tags.map(({ name, count }) => {
        const on = chosen.includes(name);
        return (
          <button key={name} type="button" aria-pressed={on} onClick={() => onChange(on ? chosen.filter((t) => t !== name) : [...chosen, name])}
            className={`inline-flex h-[30px] max-w-[220px] items-center gap-[6px] rounded-[6px] border px-[10px] ${on ? "border-ink bg-chosen font-medium text-ink" : "border-edge text-mid hover:bg-hover"}`}>
            <span className="truncate">{name}</span>
            {on ? <X size={12} aria-hidden="true" className="shrink-0" /> : <span className="tabular-nums text-soft">{count}</span>}
          </button>
        );
      })}
    </div>
  );
}
