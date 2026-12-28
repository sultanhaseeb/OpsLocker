import { Bell, Check, Fingerprint } from "lucide-react";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { flushSync } from "react-dom";
import { api, message, type AppState, type TouchID } from "./api";
import { S3Restore } from "./s3";
import type { Session } from "./sessions";
import { Field, Logo, Problem } from "./ui";

let carried = ""; // a note for the lock screen of the profile that a backup made

export function LockScreen({ state, terminals, onOpen, onRefresh, onNote }: {
  state: AppState; terminals: Session[]; onOpen: (how?: "created" | "recovered") => void; onRefresh: () => Promise<void>; onNote: (problem: string) => void;
}) {
  const first = state.profiles.length === 0;
  const [mode, setMode] = useState<"unlock" | "add" | "recover">("unlock");
  const adding = mode === "add";
  const fresh = first || adding; // making a new profile
  const forgot = mode === "recover"; // setting a new password with the recovery key
  const away = fresh || forgot;
  const [code, setCode] = useState("");
  const [cloud, setCloud] = useState(false); // restoring from S3
  const quiet = away || cloud; // no fingerprint here
  const [name, setName] = useState(first ? "Personal" : "");
  const [password, setPassword] = useState("");
  const [repeat, setRepeat] = useState("");
  const [busy, setBusy] = useState(false);
  const [waiting, setWaiting] = useState(false); // for a finger
  const [problem, setProblem] = useState("");
  const [note, setNote] = useState(carried);
  useEffect(() => { carried = ""; }, []);
  const [touch, setTouch] = useState<TouchID | null>(null);
  const [remember, setRemember] = useState(false);
  const useTouch = !quiet && !!touch?.available && touch.enabled;
  const lost = terminals.filter((t) => fresh || t.profile !== state.profile).length;

  // While Touch ID waits, macOS draws its fingerprint sign over this element. It
  // listens only while this window is in front.
  const sign = useRef<HTMLDivElement>(null);
  const listening = useRef(false);
  const gone = useRef(false);
  const failures = useRef(0);
  const checked = useRef(0);
  const enabled = useRef(false);
  const again = useRef<number>(undefined);
  const making = useRef(quiet);
  making.current = quiet;

  const spot = () => {
    const r = sign.current!.getBoundingClientRect();
    return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
  };

  // Waits for a finger without a click, for as long as this screen is here.
  async function listen() {
    if (listening.current || gone.current || quiet) return;
    listening.current = true;
    checked.current = Date.now();
    try {
      const now = await api.touchID().catch(() => ({ available: false, enabled: false }));
      if (gone.current || making.current) return;
      enabled.current = now.enabled;
      flushSync(() => { setTouch(now); setWaiting(now.available && now.enabled); });
      if (!now.available || !now.enabled) return;
      if (await api.unlockTouchID(spot())) return onOpen();
      failures.current = 0;
    } catch (err) {
      failures.current++;
      if (!gone.current && !making.current) setProblem(message(err));
    } finally {
      listening.current = false;
      if (!gone.current) setWaiting(false);
    }
    // After a few failures, wait for a sign that the user wants to try again.
    if (!gone.current && failures.current < 3) again.current = window.setTimeout(() => void latest.current(), 1000);
  }
  const latest = useRef(listen);
  latest.current = listen;

  useEffect(() => {
    const here = () => void latest.current();
    const moved = () => { if (enabled.current && Date.now() - checked.current > 2000) here(); };
    const placed = () => { if (listening.current && sign.current) void api.moveTouchID(spot()).catch(() => {}); };
    gone.current = false;
    if (quiet) void api.touchID().then(setTouch, () => setTouch({ available: false, enabled: false }));
    else here();
    addEventListener("focus", here);
    addEventListener("pointermove", moved, { passive: true });
    addEventListener("resize", placed);
    addEventListener("scroll", placed, { passive: true, capture: true });
    return () => {
      gone.current = true;
      clearTimeout(again.current);
      removeEventListener("focus", here);
      removeEventListener("pointermove", moved);
      removeEventListener("resize", placed);
      removeEventListener("scroll", placed, { capture: true });
    };
  }, [quiet]);

  // Text above the sign can appear or go away, which moves it.
  useEffect(() => { if (waiting && listening.current) void api.moveTouchID(spot()).catch(() => {}); }, [waiting, problem, note, lost, state.profiles, state.ringing]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setNote("");
    if (away && password !== repeat) return setProblem("The two passwords are different.");
    setBusy(true);
    setProblem("");
    try {
      await (fresh ? api.createProfile(name, password) : forgot ? api.recover(code, password) : api.unlock(password));
      setPassword("");
      setRepeat("");
      setCode("");
      if (remember) await api.setTouchID(true).catch((err) => onNote(message(err)));
      onOpen(fresh ? "created" : forgot ? "recovered" : undefined);
    } catch (err) {
      setProblem(message(err));
    } finally {
      setBusy(false);
    }
  }

  async function restore() {
    if (fresh && !name.trim()) return setProblem("Give the profile a name first.");
    setProblem("");
    try {
      if (await api.restoreBackup(fresh ? name : "")) await restored();
    } catch (err) {
      setProblem(message(err));
    }
  }

  async function restored() {
    const done = "Backup restored. Unlock it with the master password it had when you made it.";
    if (fresh) carried = done;
    else setNote(done);
    await onRefresh();
  }

  async function choose(id: string) {
    setProblem("");
    try {
      await api.chooseProfile(id);
      await onRefresh(); // this shows a new lock screen, for that profile
    } catch (err) {
      setProblem(message(err));
    }
  }

  function go(to: typeof mode) {
    if (to !== "unlock") void api.cancelTouchID().catch(() => {});
    setMode(to);
    setPassword(""); setRepeat(""); setCode(""); setProblem(""); setNote(""); setRemember(false);
  }

  if (!touch) return <main className="h-full bg-side" />;
  return (
    <main className="flex h-full flex-col overflow-y-auto bg-side">
      <div className="drag h-9 shrink-0" />
      <form onSubmit={submit} className="m-auto flex w-[352px] max-w-[92vw] flex-col gap-5 pb-12 pt-4">
        <Logo size={44} />
        <div className="space-y-1">
          <h1 className="text-[24px] font-semibold leading-8">{first ? "Create your profile" : fresh ? "New profile" : forgot ? "Set a new password" : "Unlock OpsLocker"}</h1>
          <p className="text-soft">
            {first ? "A profile keeps your servers and logins together, encrypted on this computer. You can add more later, such as one for work."
              : fresh ? "It has its own servers, logins, environments and master password."
              : forgot ? `Your recovery key opens ${state.profiles.find((p) => p.id === state.profile)?.name ?? "this profile"}. Then only the new password counts, and the key stays the same.`
              : state.profiles.length > 1 ? "Choose a profile." : `${state.profiles[0].name} is encrypted on this computer.`}
          </p>
        </div>
        {!away && state.profiles.length > 1 && (
          <div role="radiogroup" aria-label="Profile" className="max-h-[204px] shrink-0 overflow-y-auto rounded-[8px] border border-edge bg-surface">
            {state.profiles.map((p) => {
              const on = p.id === state.profile;
              return (
                <button key={p.id} type="button" role="radio" aria-checked={on} disabled={busy} onClick={() => { if (!on) void choose(p.id); }}
                  className={`flex h-[42px] w-full items-center gap-2 px-[14px] text-left focus-visible:-outline-offset-2 [&:not(:first-child)]:border-t [&:not(:first-child)]:border-line ${on ? "bg-chosen font-medium" : "hover:bg-hover"}`}>
                  <span className="min-w-0 flex-1 truncate">{p.name}</span>
                  {on && <Check size={16} aria-hidden="true" />}
                </button>
              );
            })}
          </div>
        )}
        {!away && state.ringing > 0 && (
          <p role="status" className="flex items-center gap-[10px] rounded-[7px] bg-blue-bg px-3 py-[10px] text-blue">
            <Bell size={16} aria-hidden="true" className="shrink-0" />
            {state.ringing === 1 ? "You have a reminder." : `You have ${state.ringing} reminders.`} Unlock to see {state.ringing === 1 ? "it" : "them"}.
          </p>
        )}
        {lost > 0 && (
          <p className="rounded-[7px] bg-amber-bg px-3 py-[10px] text-amber">
            {lost === 1 ? "A terminal is" : `${lost} terminals are`} still open in another profile. {fresh ? "Creating" : "Unlocking"} this one closes {lost === 1 ? "it" : "them"}.
          </p>
        )}
        {fresh && (
          <Field label="Profile name">
            <input className="field !h-11" autoFocus maxLength={40} autoComplete="off" value={name} placeholder="Work" onChange={(e) => setName(e.target.value)} />
          </Field>
        )}
        {useTouch && (
          <>
            <div className="flex min-h-16 items-center gap-4">
              <div ref={sign} className="grid size-16 shrink-0 place-items-center text-soft">{!waiting && <Fingerprint size={36} />}</div>
              {waiting
                ? <p role="status" className="font-medium">Touch the sensor to unlock</p>
                : <button type="button" className="btn" onClick={listen}>Try Touch ID again</button>}
            </div>
            <div className="flex items-center gap-3 text-soft"><span className="h-px flex-1 bg-line" />or<span className="h-px flex-1 bg-line" /></div>
          </>
        )}
        {forgot && (
          <Field label="Recovery key" hint="32 letters and digits. Dashes and capitals don't matter.">
            <textarea className="field !h-[68px] resize-none !py-2 font-mono" autoFocus autoComplete="off" autoCapitalize="off" autoCorrect="off" spellCheck={false} maxLength={80}
              value={code} onChange={(e) => setCode(e.target.value)} />
          </Field>
        )}
        <Field key={mode} label={forgot ? "New master password" : "Master password"} hint={away ? "At least 12 characters. A short sentence works well." : undefined}>
          <input className="field !h-11" type="password" autoFocus={!away} autoComplete="off" value={password} onChange={(e) => setPassword(e.target.value)} />
        </Field>
        {away && (
          <>
            <Field label="Repeat it">
              <input className="field !h-11" type="password" autoComplete="off" value={repeat} onChange={(e) => setRepeat(e.target.value)} />
            </Field>
            {fresh && (
              <p className="rounded-[7px] bg-amber-bg px-3 py-[10px] text-amber">
                If you forget this password, only a recovery key can open the profile. You can make one in the next step.
              </p>
            )}
          </>
        )}
        {touch.available && (fresh || !touch.enabled) && (
          <label className="flex items-center gap-[10px]">
            <input type="checkbox" className="size-4 accent-accent" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
            Use Touch ID next time
          </label>
        )}
        <Problem>{problem}</Problem>
        {note && <p role="status" className="font-medium">{note}</p>}
        <button className="btn btn-main !h-11 w-full" disabled={busy || !password || (fresh && !name.trim()) || (forgot && !code.trim())}>
          {fresh ? (busy ? "Creating profile…" : "Create profile") : forgot ? (busy ? "Setting password…" : "Set new password") : busy ? "Unlocking…" : "Unlock"}
        </button>
        <div className="flex flex-wrap gap-x-5 gap-y-2">
          {mode !== "unlock" ? <button type="button" className="text-link hover:underline" disabled={busy} onClick={() => go("unlock")}>Back</button>
            : !first && <button type="button" className="text-link hover:underline" disabled={busy} onClick={() => go("add")}>New profile</button>}
          {!forgot && <button type="button" className="text-link hover:underline" disabled={busy} onClick={restore}>Restore a backup</button>}
          {!forgot && <button type="button" className="text-link hover:underline" disabled={busy}
            onClick={() => { if (fresh && !name.trim()) return setProblem("Give the profile a name first."); setProblem(""); void api.cancelTouchID().catch(() => {}); setCloud(true); }}>Restore from S3</button>}
          {!away && state.recovery && <button type="button" className="text-link hover:underline" disabled={busy} onClick={() => go("recover")}>Forgot password?</button>}
        </div>
      </form>
      {cloud && <S3Restore name={fresh ? name : ""} onClose={() => setCloud(false)} onRestored={() => { setCloud(false); void restored(); }}
        what={fresh ? `The backup becomes the profile ${name.trim()} on this computer.`
          : `The backup replaces ${state.profiles.find((p) => p.id === state.profile)?.name ?? "this profile"} on this computer. OpsLocker keeps the replaced file beside it.`} />}
    </main>
  );
}
