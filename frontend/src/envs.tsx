import { Trash2 } from "lucide-react";
import { createContext, useContext, useState } from "react";
import { api, message, type Color, type Env } from "./api";
import { Problem } from "./ui";

/** The environments of the open profile, in the user's order. */
export const Envs = createContext<Env[]>([]);

export function useEnv(id: string): Env | undefined {
  return useContext(Envs).find((e) => e.id === id);
}

// Tailwind finds these names in the source, so write them out.
const look: Record<Color, { chip: string; dot: string }> = {
  red: { chip: "bg-red-bg text-red", dot: "bg-[#d0392c]" },
  amber: { chip: "bg-amber-bg text-amber", dot: "bg-[#dc9508]" },
  green: { chip: "bg-green-bg text-green", dot: "bg-[#1f9d63]" },
  blue: { chip: "bg-blue-bg text-blue", dot: "bg-[#3f7fc4]" },
  purple: { chip: "bg-purple-bg text-purple", dot: "bg-[#8d5fd3]" },
  grey: { chip: "bg-grey-bg text-grey", dot: "bg-[#7f8797]" },
};
const colors = Object.keys(look) as Color[];

export function EnvChip({ id }: { id: string }) {
  const env = useEnv(id);
  if (!env) return null;
  return <span title={env.name} className={`inline-block max-w-full truncate rounded-[5px] px-2 py-[2px] align-middle text-[13px] font-medium ${look[env.color].chip}`}>{env.name}</span>;
}

function Colors({ value, onChange, label }: { value: Color; onChange: (c: Color) => void; label: string }) {
  return (
    <div role="radiogroup" aria-label={label} className="flex shrink-0 gap-[2px]">
      {colors.map((c) => (
        <button key={c} type="button" role="radio" aria-checked={c === value} aria-label={c} title={c} onClick={() => onChange(c)}
          className={`grid size-6 place-items-center rounded-full border-2 ${c === value ? "border-ink" : "border-transparent hover:border-edge"}`}>
          <span className={`size-[14px] rounded-full ${look[c].dot}`} />
        </button>
      ))}
    </div>
  );
}

const ideas: { name: string; color: Color }[] = [
  { name: "Prod", color: "red" }, { name: "Staging", color: "amber" }, { name: "Dev", color: "blue" }, { name: "Test", color: "green" },
];

/** A row that adds an environment. It is not a form, because it is used inside one. */
export function NewEnv({ onAdded, focus }: { onAdded: (e: Env) => void | Promise<void>; focus?: boolean }) {
  const envs = useContext(Envs);
  const [name, setName] = useState("");
  const [color, setColor] = useState<Color>("green");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const left = ideas.filter((i) => !envs.some((e) => e.name.toLowerCase() === i.name.toLowerCase()));

  async function add(e: { name: string; color: Color }) {
    if (busy) return;
    setBusy(true);
    setProblem("");
    try {
      const saved = await api.saveEnv({ id: "", ask: e.color === "red", ...e });
      setName("");
      await onAdded(saved);
    } catch (err) {
      setProblem(message(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-2">
      <div className="flex items-center gap-2">
        <input className="field !w-0 flex-1" aria-label="Name of the new environment" placeholder="New environment" maxLength={24} autoFocus={focus}
          value={name} onChange={(e) => { setName(e.target.value); setProblem(""); }}
          onKeyDown={(e) => { if (e.key === "Enter") { e.preventDefault(); if (name.trim()) void add({ name, color }); } }} />
        <Colors label="Colour of the new environment" value={color} onChange={setColor} />
        <button type="button" className="btn !h-[38px]" disabled={busy || !name.trim()} onClick={() => add({ name, color })}>Add</button>
      </div>
      {left.length > 0 && !name && (
        <p className="text-soft">Or add{" "}
          {left.map((i, n) => <span key={i.name}>{n > 0 && ", "}<button type="button" className="text-link hover:underline" disabled={busy} onClick={() => add(i)}>{i.name}</button></span>)}
        </p>
      )}
      <Problem>{problem}</Problem>
    </div>
  );
}

/** Chooses the environment of an item, or makes a new one on the spot. */
export function EnvChoice({ value, onChange, onAdded }: { value: string; onChange: (id: string) => void; onAdded: () => Promise<void> }) {
  const envs = useContext(Envs);
  const [adding, setAdding] = useState(false);
  const pill = (on: boolean) => `inline-flex h-[34px] max-w-full items-center gap-2 rounded-[7px] border px-3 ${on ? "border-ink bg-chosen font-medium text-ink" : "border-edge text-mid hover:bg-hover"}`;
  return (
    <div>
      <span className="mb-[6px] block font-medium">Environment</span>
      <div className="flex flex-wrap gap-2">
        <div role="radiogroup" aria-label="Environment" className="contents">
          <button type="button" role="radio" aria-checked={!envs.some((e) => e.id === value)} className={pill(!envs.some((e) => e.id === value))} onClick={() => onChange("")}>None</button>
          {envs.map((e) => (
            <button key={e.id} type="button" role="radio" aria-checked={e.id === value} className={pill(e.id === value)} onClick={() => onChange(e.id)}>
              <span aria-hidden="true" className={`size-[10px] shrink-0 rounded-full ${look[e.color].dot}`} /><span className="truncate">{e.name}</span>
            </button>
          ))}
        </div>
        {!adding && <button type="button" className="btn btn-quiet" onClick={() => setAdding(true)}>Add environment</button>}
      </div>
      {adding && <div className="mt-3"><NewEnv focus onAdded={async (e) => { await onAdded(); onChange(e.id); setAdding(false); }} /></div>}
    </div>
  );
}

/** The list in Settings. */
export function EnvSettings({ count, onChanged }: { count: (id: string) => number; onChanged: () => Promise<void> }) {
  const envs = useContext(Envs);
  return (
    <div>
      <span className="mb-[6px] block font-medium">Environments</span>
      <div className="space-y-2">
        {envs.map((e) => <EnvRow key={e.id} env={e} count={count(e.id)} onChanged={onChanged} />)}
        <NewEnv onAdded={onChanged} />
      </div>
    </div>
  );
}

function EnvRow({ env, count, onChanged }: { env: Env; count: number; onChanged: () => Promise<void> }) {
  const [name, setName] = useState(env.name);
  const [asking, setAsking] = useState(false);
  const [problem, setProblem] = useState("");
  async function attempt(fn: () => Promise<unknown>) {
    setProblem("");
    try { await fn(); await onChanged(); } catch (e) { setProblem(message(e)); }
  }
  const rename = () => {
    if (name.trim() === env.name) return setName(env.name);
    void attempt(async () => setName((await api.saveEnv({ ...env, name })).name));
  };
  if (asking) {
    return (
      <div className="flex min-h-[38px] items-center gap-2">
        <span className="min-w-0 flex-1 font-medium">Delete {env.name}? {count === 1 ? "1 item will" : `${count} items will`} have no environment.</span>
        <button type="button" className="btn" autoFocus onClick={() => setAsking(false)}>Keep it</button>
        <button type="button" className="btn btn-danger" onClick={() => attempt(() => api.deleteEnv(env.id))}>Delete</button>
      </div>
    );
  }
  return (
    <div>
      <div className="flex items-center gap-2">
        <input className="field !w-0 flex-1" aria-label={`Name of ${env.name}`} maxLength={24} value={name} onChange={(e) => setName(e.target.value)} onBlur={rename}
          onKeyDown={(e) => { if (e.key === "Enter") e.currentTarget.blur(); }} />
        <Colors label={`Colour of ${env.name}`} value={env.color} onChange={(color) => attempt(() => api.saveEnv({ ...env, color }))} />
        <button type="button" className="btn btn-quiet !h-[38px] !px-[9px]" aria-label={`Delete ${env.name}`} title="Delete"
          onClick={() => (count ? setAsking(true) : void attempt(() => api.deleteEnv(env.id)))}><Trash2 size={15} strokeWidth={1.7} /></button>
      </div>
      <Problem>{problem}</Problem>
    </div>
  );
}
