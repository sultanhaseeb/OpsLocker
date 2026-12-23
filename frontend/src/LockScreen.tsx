import { Fingerprint } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { api, message, type AppState, type TouchID } from "./api";
import { Field, Logo, Problem } from "./ui";

let asked = false; // Touch ID has been offered since the app started

export function LockScreen({ state, onOpen, onRefresh, onNote }: {
  state: AppState; onOpen: () => void; onRefresh: () => void; onNote: (problem: string) => void;
}) {
  const fresh = !state.exists;
  const [password, setPassword] = useState("");
  const [repeat, setRepeat] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [note, setNote] = useState("");
  const [touch, setTouch] = useState<TouchID | null>(null);
  const [remember, setRemember] = useState(false);
  const useTouch = !!touch?.available && touch.enabled;

  useEffect(() => {
    void api.touchID().then((t) => {
      setTouch(t);
      // Ask straight away when the app opens, but not after a lock: nobody may
      // be at the computer then.
      if (t.available && t.enabled && !asked) void unlockWithTouch();
      asked = true;
    }, () => setTouch({ available: false, enabled: false }));
  }, []);

  async function unlockWithTouch() {
    setProblem("");
    setBusy(true);
    try {
      if (await api.unlockTouchID()) return onOpen();
    } catch (err) {
      setProblem(message(err));
      void api.touchID().then(setTouch, () => {});
    } finally {
      setBusy(false);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setNote("");
    if (fresh && password !== repeat) return setProblem("The two passwords are different.");
    setBusy(true);
    setProblem("");
    try {
      await (fresh ? api.create(password) : api.unlock(password));
      setPassword("");
      setRepeat("");
      if (remember) await api.setTouchID(true).catch((err) => onNote(message(err)));
      onOpen();
    } catch (err) {
      setProblem(message(err));
    } finally {
      setBusy(false);
    }
  }

  async function restore() {
    setProblem("");
    try {
      if (await api.restoreBackup()) {
        setNote("Backup restored. Unlock it with the master password it had when you made it.");
        onRefresh();
      }
    } catch (err) {
      setProblem(message(err));
    }
  }

  if (!touch) return <main className="h-full bg-side" />;
  return (
    <main className="flex h-full flex-col overflow-y-auto bg-side">
      <div className="drag h-9 shrink-0" />
      <form onSubmit={submit} className="m-auto flex w-[352px] max-w-[92vw] flex-col gap-5 pb-12 pt-4">
        <Logo size={44} />
        <div className="space-y-1">
          <h1 className="text-[24px] font-semibold leading-8">{fresh ? "Create your vault" : "Unlock OpsLocker"}</h1>
          <p className="text-soft">
            {fresh ? "The master password encrypts everything you save on this computer." : "Your vault is encrypted on this computer."}
          </p>
        </div>
        {useTouch && (
          <>
            <button type="button" className="btn btn-main !h-11 w-full" autoFocus disabled={busy} onClick={unlockWithTouch}>
              <Fingerprint size={18} />{busy && !password ? "Waiting for Touch ID…" : "Unlock with Touch ID"}
            </button>
            <div className="flex items-center gap-3 text-soft"><span className="h-px flex-1 bg-line" />or<span className="h-px flex-1 bg-line" /></div>
          </>
        )}
        <Field label="Master password" hint={fresh ? "At least 12 characters. A short sentence works well." : undefined}>
          <input className="field !h-11" type="password" autoFocus={!useTouch} autoComplete="off" value={password} onChange={(e) => setPassword(e.target.value)} />
        </Field>
        {fresh && (
          <>
            <Field label="Repeat it">
              <input className="field !h-11" type="password" autoComplete="off" value={repeat} onChange={(e) => setRepeat(e.target.value)} />
            </Field>
            <p className="rounded-[7px] bg-staging-bg px-3 py-[10px] text-staging">
              If you forget this password, nobody can open the vault. Write it down and keep it somewhere safe.
            </p>
          </>
        )}
        {touch?.available && !touch.enabled && (
          <label className="flex items-center gap-[10px]">
            <input type="checkbox" className="size-4 accent-accent" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
            Use Touch ID next time
          </label>
        )}
        <Problem>{problem}</Problem>
        {note && <p role="status" className="font-medium">{note}</p>}
        <button className={`btn !h-11 w-full ${useTouch ? "!rounded-[7px]" : "btn-main"}`} disabled={busy || !password}>
          {fresh ? (busy ? "Creating vault…" : "Create vault") : busy && password ? "Unlocking…" : "Unlock"}
        </button>
        <button type="button" className="self-start text-link hover:underline" onClick={restore}>Restore a backup</button>
      </form>
    </main>
  );
}
