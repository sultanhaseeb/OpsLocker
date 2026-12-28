import { useEffect, useState, type FormEvent } from "react";
import { api, message, type AppState, type Prefs, type TouchID } from "./api";
import { EnvSettings } from "./envs";
import { S3Problem, S3Setup } from "./s3";
import { Select } from "./Select";
import { useNow, whenInside } from "./time";
import { RecoveryDialog } from "./recovery";
import { Choice, Dialog, Field, Footer, Problem } from "./ui";
import { getTheme, setTheme, type Theme } from "./theme";

/** Brings a form that has just opened at the end of the dialog into view. */
const reveal = (f: HTMLFormElement | null) => f?.scrollIntoView({ block: "end" });

export function Settings({ state, profile, count, onClose, onChanged, onDeleted, say }: {
  state: AppState; profile: string; count: (env: string) => number;
  onClose: () => void; onChanged: () => Promise<void>; onDeleted: () => void; say: (t: string, more?: { stay?: boolean }) => void;
}) {
  const [name, setName] = useState(profile);
  const [deleting, setDeleting] = useState(false);
  const [confirm, setConfirm] = useState("");
  const [theme, choose] = useState<Theme>(getTheme());
  const [changing, setChanging] = useState(false);
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [repeat, setRepeat] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [recovery, setRecovery] = useState(false);
  const [cloud, setCloud] = useState(false); // choosing a bucket
  const [sending, setSending] = useState(false);
  const [cloudProblem, setCloudProblem] = useState("");
  const now = useNow();
  const [touch, setTouch] = useState<TouchID | null>(null);
  const asking = state.prefs.confirm === "on";
  const checkTouch = () => api.touchID().then(setTouch, () => {});
  useEffect(() => void checkTouch(), []);

  async function attempt(fn: () => Promise<void>) {
    setProblem("");
    setBusy(true);
    try { await fn(); } catch (e) { setProblem(message(e)); } finally { setBusy(false); }
  }
  const prefs = (p: Partial<Prefs>) => attempt(async () => { await api.setPrefs({ ...state.prefs, ...p }); await onChanged(); });
  const rename = () => {
    if (name.trim() === profile) return setName(profile);
    void attempt(async () => { await api.renameProfile(name); setName(name.trim()); await onChanged(); });
  };
  const remove = (e: FormEvent) => {
    e.preventDefault();
    void attempt(async () => { await api.deleteProfile(confirm); onDeleted(); });
  };
  async function backUp() {
    setSending(true);
    setCloudProblem("");
    try { await api.backupS3(); await onChanged(); } catch (e) { setCloudProblem(message(e)); }
    setSending(false);
  }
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
      say(`Master password changed. Older backups still open with the old one.${state.recovery ? " Your recovery key stays the same." : ""}${off ? " Touch ID is off; turn it on again in Settings." : ""}`);
    });
  };

  return (
    <Dialog title="Settings" onClose={onClose}>
      <div className="space-y-5 px-6 pb-6 pt-4">
        <Field label="Profile name">
          <input className="field" maxLength={40} value={name} onChange={(e) => setName(e.target.value)} onBlur={rename}
            onKeyDown={(e) => { if (e.key === "Enter") e.currentTarget.blur(); }} />
        </Field>
        <EnvSettings count={count} onChanged={onChanged} />
        <div className="grid grid-cols-2 gap-4">
          <div>
            <span className="mb-[6px] block font-medium">Lock when idle for</span>
            <Select label="Lock when idle for" value={state.prefs.autoLockMinutes} onChange={(autoLockMinutes) => prefs({ autoLockMinutes })}
              options={[1, 5, 10, 15, 30, 60].map((n) => ({ value: n, label: n === 1 ? "1 minute" : `${n} minutes` }))} />
          </div>
          <div>
            <span className="mb-[6px] block font-medium">Clear copied passwords after</span>
            <Select label="Clear copied passwords after" value={state.prefs.clipboardSeconds} onChange={(clipboardSeconds) => prefs({ clipboardSeconds })}
              options={[10, 20, 30, 60].map((n) => ({ value: n, label: `${n} seconds` }))} />
          </div>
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
              onClick={() => attempt(async () => { await api.setTouchID(!touch.enabled); await checkTouch(); await onChanged(); })}>
              {touch.enabled ? "Turn off Touch ID" : "Turn on Touch ID"}
            </button>
          </div>
        )}
        <div>
          <span className="mb-[6px] block font-medium">Confirm that it's you</span>
          <p className="mb-2 text-soft">Asks for {touch?.enabled ? "your fingerprint or master password" : "your master password"} each time, even while the vault is unlocked. Another program that clicks in this window can't answer.</p>
          <div className="space-y-2">
            <label className="flex items-center gap-[10px]">
              <input type="checkbox" className="size-4 accent-accent" checked={asking} disabled={busy} onChange={() => prefs({ confirm: asking ? "off" : "on" })} />
              Before showing or copying a password
            </label>
            {asking && state.envs.map((e) => (
              <label key={e.id} className="flex items-center gap-[10px]">
                <input type="checkbox" className="size-4 accent-accent" checked={e.ask} disabled={busy}
                  onChange={() => attempt(async () => { await api.saveEnv({ ...e, ask: !e.ask }); await onChanged(); })} />
                <span className="min-w-0 truncate">Before connecting to a server in {e.name}</span>
              </label>
            ))}
          </div>
        </div>
        <div>
          <span className="mb-[6px] block font-medium">Recovery key</span>
          <p className="mb-2 text-soft">
            {state.recovery ? "Your recovery key opens this profile if you forget your master password. If you lost the key, or someone saw it, make a new one."
              : "It opens this profile if you forget your master password. Without one, a forgotten password means that everything here is lost."}
          </p>
          <button className="btn" disabled={busy} onClick={() => setRecovery(true)}>{state.recovery ? "Make a new key" : "Make a recovery key"}</button>
        </div>
        <div>
          <span className="mb-[6px] block font-medium">Appearance</span>
          <Choice label="Appearance" value={theme} onChange={(t) => { choose(t); setTheme(t); }}
            options={[{ value: "system", label: "System" }, { value: "light", label: "Light" }, { value: "dark", label: "Dark" }]} />
        </div>
        <div>
          <span className="mb-[6px] block font-medium">Backup</span>
          <p className="mb-2 text-soft">
            OpsLocker keeps a copy for each of the last 7 days you used it, but on this computer. Save one somewhere else as well, such as a USB stick or cloud storage. Backups stay encrypted.
          </p>
          <button className="btn" disabled={busy} onClick={() => attempt(async () => { const p = await api.exportBackup(); if (p) say(`Backup saved to ${p}`); })}>
            Save a backup
          </button>
        </div>
        <div>
          <span className="mb-[6px] block font-medium">Backup to S3</span>
          <p className="mb-2 break-words text-soft">
            {!state.s3 ? "Save an encrypted copy of this profile in your own AWS bucket, through the AWS CLI."
              : `Bucket ${state.s3.bucket}. ${state.s3.savedAt ? `Last backup ${whenInside(new Date(state.s3.savedAt), now)}.` : "No backup yet."}`}
          </p>
          {state.s3 ? (
            <div className="flex flex-wrap gap-2">
              <button className="btn" disabled={busy || sending} onClick={() => void backUp()}>{sending ? "Backing up…" : "Back up now"}</button>
              <button className="btn btn-quiet" disabled={sending} onClick={() => setCloud(true)}>Change</button>
              <button className="btn btn-quiet" disabled={sending} onClick={() => attempt(async () => { await api.stopS3(); setCloudProblem(""); await onChanged(); })}>Turn off</button>
            </div>
          ) : <button className="btn" disabled={busy} onClick={() => setCloud(true)}>Set up S3 backup</button>}
          {cloudProblem && state.s3 && <div className="mt-3"><S3Problem profile={state.s3.profile} onSignedIn={() => void backUp()}>{cloudProblem}</S3Problem></div>}
        </div>
        {changing ? (
          <form ref={reveal} onSubmit={change} className="space-y-3 border-t border-line pt-4">
            <Field label="Current master password"><input className="field" type="password" autoFocus value={current} onChange={(e) => setCurrent(e.target.value)} /></Field>
            <Field label="New master password" hint="At least 12 characters."><input className="field" type="password" value={next} onChange={(e) => setNext(e.target.value)} /></Field>
            <Field label="Repeat it"><input className="field" type="password" value={repeat} onChange={(e) => setRepeat(e.target.value)} /></Field>
            <div className="flex gap-2">
              <button className="btn btn-main" disabled={busy || !current || !next}>{busy ? "Changing…" : "Change password"}</button>
              <button type="button" className="btn !h-[38px]" onClick={() => setChanging(false)}>Cancel</button>
            </div>
          </form>
        ) : deleting ? (
          <form ref={reveal} onSubmit={remove} className="space-y-3 border-t border-line pt-4">
            <p><strong className="font-medium">Delete {profile}?</strong> This deletes its servers, logins and daily backups from this computer. You can't undo this. Backups you saved elsewhere stay.</p>
            <Field label="Master password of this profile"><input className="field" type="password" autoFocus autoComplete="off" value={confirm} onChange={(e) => setConfirm(e.target.value)} /></Field>
            <div className="flex gap-2">
              <button className="btn btn-danger !h-[38px]" disabled={busy || !confirm}>{busy ? "Deleting…" : "Delete profile"}</button>
              <button type="button" className="btn !h-[38px]" onClick={() => { setDeleting(false); setConfirm(""); setProblem(""); }}>Keep it</button>
            </div>
          </form>
        ) : (
          <div className="flex gap-2">
            <button className="btn" onClick={() => setChanging(true)}>Change master password</button>
            <button className="btn btn-quiet !text-danger" onClick={() => setDeleting(true)}>Delete profile</button>
          </div>
        )}
        <Problem>{problem}</Problem>
      </div>
      <Footer>
        <p className="selectable min-w-0 flex-1 break-all text-[13px] leading-[18px] text-soft">OpsLocker {state.version}<br />{state.path}</p>
        <button className="btn btn-main" onClick={onClose}>Done</button>
      </Footer>
      {cloud && <S3Setup profile={profile} now={state.s3} onClose={() => { setCloud(false); void onChanged(); }}
        onSaved={() => { setCloud(false); setCloudProblem(""); void onChanged(); }} />}
      {recovery && <RecoveryDialog profile={profile} has={state.recovery} seconds={state.prefs.clipboardSeconds} onClose={() => setRecovery(false)}
        onSaved={(text) => { setRecovery(false); void checkTouch(); void onChanged(); onClose(); say(text, { stay: true }); }} />}
    </Dialog>
  );
}
