import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { api, message, type S3Copy, type S3Target } from "./api";
import { Select } from "./Select";
import { useNow, when } from "./time";
import { Dialog, Field, Footer, Problem } from "./ui";

const size = (bytes: number) => (bytes < 1024 * 1024 ? `${Math.max(1, Math.round(bytes / 1024))} KB` : `${(bytes / 1024 / 1024).toFixed(1)} MB`);

/** Shows a problem with AWS, with a way to sign in when that is what is missing. */
export function S3Problem({ profile, onSignedIn, children }: { profile: string; onSignedIn: () => void; children: string }) {
  const [waiting, setWaiting] = useState(false);
  const [failed, setFailed] = useState("");
  useEffect(() => setFailed(""), [children]);
  if (!children) return null;
  if (children !== "Sign in to AWS first.") return <Problem>{children}</Problem>;
  return (
    <div className="space-y-2">
      <Problem>{failed || "You are not signed in to AWS, or your sign-in has expired."}</Problem>
      <button type="button" className="btn" disabled={waiting} onClick={() => {
        setWaiting(true);
        setFailed("");
        void api.s3SignIn(profile).then(onSignedIn, (e) => setFailed(message(e))).finally(() => setWaiting(false));
      }}>{waiting ? "Finish it in your browser…" : "Sign in to AWS"}</button>
    </div>
  );
}

/** Where the bucket is. OpsLocker uses the AWS CLI for the rest. */
function Bucket({ to, onChange, onProblem }: { to: S3Target; onChange: (part: Partial<S3Target>) => void; onProblem: (text: string) => void }) {
  const [names, setNames] = useState<string[]>([]);
  useEffect(() => {
    void api.s3Profiles().then((found) => {
      setNames(found);
      if (!to.profile && found.length) onChange({ profile: found.includes("default") ? "default" : found[0] });
    }, (e) => onProblem(message(e)));
  }, []);
  const options = [...new Set([...names, ...(to.profile ? [to.profile] : [])])];
  return (
    <>
      <Field label="Bucket">
        <input className="field" data-focus autoComplete="off" autoCapitalize="off" autoCorrect="off" spellCheck={false} maxLength={63} value={to.bucket} placeholder="my-opslocker-backup"
          onChange={(e) => onChange({ bucket: e.target.value.trim() })} />
      </Field>
      <div className="grid grid-cols-2 gap-4">
        <div className="min-w-0">
          <span className="mb-[6px] block font-medium">AWS profile</span>
          <Select label="AWS profile" value={to.profile} onChange={(profile) => onChange({ profile })}
            options={options.length ? options.map((n) => ({ value: n, label: n })) : [{ value: "", label: "Default" }]} />
        </div>
        <Field label="Region (optional)">
          <input className="field" autoComplete="off" autoCapitalize="off" autoCorrect="off" spellCheck={false} maxLength={32} value={to.region} placeholder="From the profile"
            onChange={(e) => onChange({ region: e.target.value.trim() })} />
        </Field>
      </div>
    </>
  );
}

const nowhere: S3Target = { bucket: "", profile: "", region: "" };

/** Chooses the bucket for the open profile and saves a first copy there. */
export function S3Setup({ profile, now, onClose, onSaved }: { profile: string; now: S3Target | null; onClose: () => void; onSaved: () => void }) {
  const [to, setTo] = useState<S3Target>(now ? { bucket: now.bucket, profile: now.profile, region: now.region } : nowhere);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  async function save() {
    setBusy(true);
    setProblem("");
    try {
      await api.setS3(to);
      await api.backupS3();
      onSaved();
    } catch (err) {
      setProblem(message(err));
      setBusy(false);
    }
  }
  return (
    <Dialog title="Back up to S3" onClose={onClose}>
      <form onSubmit={(e: FormEvent) => { e.preventDefault(); void save(); }}>
        <div className="space-y-5 px-6 pb-6 pt-1">
          <p className="break-words text-soft">
            Saves an encrypted copy of {profile} in your own bucket. OpsLocker uses the AWS CLI on this computer and never saves your AWS keys. The bucket needs versioning, so that it keeps older copies.
          </p>
          <Bucket to={to} onChange={(part) => setTo((t) => ({ ...t, ...part }))} onProblem={setProblem} />
          <S3Problem profile={to.profile} onSignedIn={() => void save()}>{problem}</S3Problem>
        </div>
        <Footer>
          <button type="button" className="btn !h-[38px]" onClick={onClose}>Cancel</button>
          <button className="btn btn-main" disabled={busy || !to.bucket}>{busy ? "Backing up…" : "Save and back up"}</button>
        </Footer>
      </form>
    </Dialog>
  );
}

/** Finds a copy in a bucket and restores it, also on a computer without a vault. */
export function S3Restore({ what, name, onClose, onRestored }: { what: ReactNode; name: string; onClose: () => void; onRestored: () => void }) {
  const [to, setTo] = useState<S3Target>(nowhere);
  const [copies, setCopies] = useState<S3Copy[] | null>(null);
  const [chosen, setChosen] = useState(0);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const now = useNow();
  async function go() {
    setBusy(true);
    setProblem("");
    try {
      if (copies?.length) {
        await api.restoreS3(to, copies[chosen], name);
        return onRestored();
      }
      setCopies(await api.s3Copies(to));
      setChosen(0);
    } catch (err) {
      setProblem(message(err));
    }
    setBusy(false);
  }
  return (
    <Dialog title="Restore from S3" onClose={onClose}>
      <form onSubmit={(e: FormEvent) => { e.preventDefault(); void go(); }}>
        <div className="space-y-5 px-6 pb-6 pt-1">
          <p className="break-words text-soft">{what}</p>
          <Bucket to={to} onChange={(part) => { setTo((t) => ({ ...t, ...part })); setCopies(null); }} onProblem={setProblem} />
          {copies?.length === 0 && <p role="status">There are no OpsLocker backups in this bucket.</p>}
          {!!copies?.length && (
            <div role="radiogroup" aria-label="Backup" className="max-h-[212px] overflow-y-auto rounded-[8px] border border-edge">
              {copies.map((c, i) => (
                <button key={c.key + c.version} type="button" role="radio" aria-checked={i === chosen} disabled={busy} onClick={() => setChosen(i)}
                  className={`flex h-[42px] w-full items-center gap-3 px-[14px] text-left focus-visible:-outline-offset-2 [&:not(:first-child)]:border-t [&:not(:first-child)]:border-line ${i === chosen ? "bg-chosen font-medium" : "hover:bg-hover"}`}>
                  <span className="min-w-0 flex-1 truncate">{c.name}</span>
                  <span className="shrink-0 font-normal text-soft">{when(new Date(c.at), now)}, {size(c.size)}</span>
                </button>
              ))}
            </div>
          )}
          <S3Problem profile={to.profile} onSignedIn={() => void go()}>{problem}</S3Problem>
        </div>
        <Footer>
          <button type="button" className="btn !h-[38px]" onClick={onClose}>Cancel</button>
          <button className="btn btn-main" disabled={busy || !to.bucket}>
            {copies?.length ? (busy ? "Restoring…" : "Restore this backup") : busy ? "Looking…" : "Show backups"}
          </button>
        </Footer>
      </form>
    </Dialog>
  );
}
