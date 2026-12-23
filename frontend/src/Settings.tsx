import { useEffect, useState, type FormEvent } from "react";
import { api, message, type AppState, type Prefs, type TouchID } from "./api";
import { Choice, Dialog, Field, Footer, Problem } from "./ui";
import { getTheme, setTheme, type Theme } from "./theme";

export function Settings({ state, onClose, onChanged, say }: { state: AppState; onClose: () => void; onChanged: () => void; say: (t: string) => void }) {
  const [theme, choose] = useState<Theme>(getTheme());
  const [changing, setChanging] = useState(false);
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [repeat, setRepeat] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [touch, setTouch] = useState<TouchID | null>(null);
  const checkTouch = () => api.touchID().then(setTouch, () => {});
  useEffect(() => void checkTouch(), []);

  async function attempt(fn: () => Promise<void>) {
    setProblem("");
    setBusy(true);
    try { await fn(); } catch (e) { setProblem(message(e)); } finally { setBusy(false); }
  }
  const prefs = (p: Partial<Prefs>) => attempt(async () => { await api.setPrefs({ ...state.prefs, ...p }); onChanged(); });
  const change = (e: FormEvent) => {
    e.preventDefault();
    if (next !== repeat) return setProblem("The two new passwords are different.");
    void attempt(async () => {
      await api.changePassword(current, next);
      setChanging(false);
      setCurrent(""); setNext(""); setRepeat("");
      const now = await api.touchID();
      const off = touch?.enabled && !now.enabled;
      setTouch(now);
      say(`Master password changed. Older backups still open with the old one.${off ? " Touch ID is off; turn it on again in Settings." : ""}`);
    });
  };

  return (
    <Dialog title="Settings" onClose={onClose}>
      <div className="space-y-5 px-6 pb-6 pt-4">
        <div className="grid grid-cols-2 gap-4">
          <Field label="Lock when idle for">
            <select className="field" value={state.prefs.autoLockMinutes} onChange={(e) => prefs({ autoLockMinutes: Number(e.target.value) })}>
              {[1, 5, 10, 15, 30, 60].map((n) => <option key={n} value={n}>{n === 1 ? "1 minute" : `${n} minutes`}</option>)}
            </select>
          </Field>
          <Field label="Clear copied passwords after">
            <select className="field" value={state.prefs.clipboardSeconds} onChange={(e) => prefs({ clipboardSeconds: Number(e.target.value) })}>
              {[10, 20, 30, 60].map((n) => <option key={n} value={n}>{n} seconds</option>)}
            </select>
          </Field>
        </div>
        {touch && (touch.available || touch.enabled) && (
          <div>
            <span className="mb-[6px] block font-medium">Touch ID</span>
            <p className="mb-2 text-soft">
              {touch.enabled
                ? "Your fingerprint unlocks the vault on this Mac. You still need the master password for backups, and after you add or remove a fingerprint."
                : "Unlock the vault on this Mac with your fingerprint. Your master password is not stored."}
            </p>
            <button className="btn" disabled={busy || (!touch.enabled && !touch.available)}
              onClick={() => attempt(async () => { await api.setTouchID(!touch.enabled); await checkTouch(); })}>
              {touch.enabled ? "Turn off Touch ID" : "Turn on Touch ID"}
            </button>
          </div>
        )}
        <div>
          <span className="mb-[6px] block font-medium">Appearance</span>
          <Choice label="Appearance" value={theme} onChange={(t) => { choose(t); setTheme(t); }}
            options={[{ value: "system", label: "System" }, { value: "light", label: "Light" }, { value: "dark", label: "Dark" }]} />
        </div>
        <div>
          <span className="mb-[6px] block font-medium">Backup</span>
          <p className="mb-2 text-soft">
            OpsLocker keeps a copy for each of the last 7 days you used it, but on this computer. Save one to another disk as well. Backups stay encrypted.
          </p>
          <button className="btn" disabled={busy} onClick={() => attempt(async () => { const p = await api.exportBackup(); if (p) say(`Backup saved to ${p}`); })}>
            Save a backup
          </button>
        </div>
        {changing ? (
          <form onSubmit={change} className="space-y-3 border-t border-line pt-4">
            <Field label="Current master password"><input className="field" type="password" autoFocus value={current} onChange={(e) => setCurrent(e.target.value)} /></Field>
            <Field label="New master password" hint="At least 12 characters."><input className="field" type="password" value={next} onChange={(e) => setNext(e.target.value)} /></Field>
            <Field label="Repeat it"><input className="field" type="password" value={repeat} onChange={(e) => setRepeat(e.target.value)} /></Field>
            <div className="flex gap-2">
              <button className="btn btn-main" disabled={busy || !current || !next}>{busy ? "Changing…" : "Change password"}</button>
              <button type="button" className="btn !h-[38px]" onClick={() => setChanging(false)}>Cancel</button>
            </div>
          </form>
        ) : (
          <button className="btn" onClick={() => setChanging(true)}>Change master password</button>
        )}
        <Problem>{problem}</Problem>
      </div>
      <Footer>
        <p className="selectable min-w-0 flex-1 break-all text-[13px] leading-[18px] text-soft">OpsLocker {state.version}<br />{state.path}</p>
        <button className="btn btn-main" onClick={onClose}>Done</button>
      </Footer>
    </Dialog>
  );
}
