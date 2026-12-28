import { useEffect, useState, type FormEvent } from "react";
import { api, message } from "./api";
import { Dialog, Field, Footer, Problem } from "./ui";

/** Shows a new recovery key once. It replaces the old one only when the user saves it. */
export function RecoveryDialog({ profile, has, seconds, first, onClose, onSaved }: {
  profile: string; has: boolean; seconds: number; first?: boolean; onClose: () => void; onSaved: (text: string) => void;
}) {
  const [code, setCode] = useState("");
  const [copied, setCopied] = useState(false);
  const [written, setWritten] = useState(false);
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  useEffect(() => { void api.newRecovery().then(setCode, (e) => setProblem(message(e))); }, []);

  async function save(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setProblem("");
    try {
      const before = await api.touchID();
      await api.saveRecovery(password);
      const off = before.enabled && !(await api.touchID()).enabled;
      onSaved(`Recovery key saved. Save a new backup on another disk too, because older backups don't open with this key.${off ? " Touch ID is off; turn it on again in Settings." : ""}`);
    } catch (err) {
      setProblem(message(err));
      setBusy(false);
    }
  }

  const groups = code.split("-");
  return (
    <Dialog title={has ? "Make a new recovery key" : "Make a recovery key"} onClose={onClose}>
      <form onSubmit={save}>
        <div className="space-y-5 px-6 pb-6 pt-1">
          <p className="break-words text-soft">
            If you forget your master password, this key opens {profile}. Without the password or this key, nobody can open it.
            {has && " When you save this one, the key you have now stops working."}
          </p>
          <div className="flex items-center gap-4 rounded-[8px] border border-edge bg-side px-4 py-3">
            <p aria-label="Recovery key" className="selectable min-h-12 flex-1 font-mono text-[16px] leading-6">
              {code && <>{groups.slice(0, 4).join("-")}-<br />{groups.slice(4).join("-")}</>}
            </p>
            <button type="button" className="btn" disabled={!code}
              onClick={() => void api.copyRecovery().then(() => setCopied(true), (e) => setProblem(message(e)))}>Copy</button>
          </div>
          <p>
            Write it on paper and keep it somewhere safe, not on this computer. You see it only now.
            {copied && <span role="status" className="mt-1 block text-soft">Copied. The clipboard clears in {seconds} seconds.</span>}
          </p>
          <label className="flex items-center gap-[10px]">
            <input type="checkbox" className="size-4 accent-accent" checked={written} disabled={!code} onChange={(e) => setWritten(e.target.checked)} />
            I wrote it down
          </label>
          <Field label="Master password" hint="To save the key.">
            <input className="field" type="password" autoComplete="off" value={password} onChange={(e) => setPassword(e.target.value)} />
          </Field>
          <Problem>{problem}</Problem>
        </div>
        <Footer>
          <button type="button" className="btn !h-[38px]" onClick={onClose}>{first ? "Not now" : "Cancel"}</button>
          <button className="btn btn-main" disabled={busy || !written || !password}>{busy ? "Saving…" : "Save recovery key"}</button>
        </Footer>
      </form>
    </Dialog>
  );
}
