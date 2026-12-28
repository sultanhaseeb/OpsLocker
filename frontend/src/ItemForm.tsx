import { useState, type CSSProperties, type FormEvent } from "react";
import { api, message, type Item, type ItemInput, type Kind, type PickedKey } from "./api";
import { EnvChoice } from "./envs";
import { expiresAt, ExpiryFields, firstExpiry } from "./expiry";
import { TagInput, withText } from "./tags";
import { Choice, Dialog, Field, Footer, Problem } from "./ui";

const examples: Record<Kind, string> = { server: "api-bastion", login: "Grafana", variable: "API_KEY" };
const nouns: Record<Kind, string> = { server: "server", login: "login", variable: "variable" };

export function ItemForm({ item, start, project, projects, known, onEnvs, onClose, onSaved, onDeleted }: {
  item: Item | null; start: Kind; project: string; projects: string[]; known: string[]; onEnvs: () => Promise<void>;
  onClose: () => void; onSaved: (i: Item, keyPath: string) => void; onDeleted: () => void;
}) {
  const [kind, setKind] = useState<Kind>(item?.kind ?? start);
  const [f, setF] = useState({
    name: item?.name ?? "", project: item?.project ?? project, env: item?.env ?? "", url: item?.url ?? "",
    host: item?.host ?? "", port: String(item?.port || 22), username: item?.username ?? "",
  });
  const [tags, setTags] = useState(item?.tags ?? []);
  const [tagText, setTagText] = useState(""); // typed, but not a tag yet
  const [password, setPassword] = useState<string | null>(null);
  const [shown, setShown] = useState(false);
  const [expiry, setExpiry] = useState(() => firstExpiry(item));
  const [picked, setPicked] = useState<PickedKey | null>(null);
  const [pasting, setPasting] = useState(false);
  const [keyText, setKeyText] = useState("");
  const [removeKey, setRemoveKey] = useState(false);
  const [passphrase, setPassphrase] = useState<string | null>(null);
  const [needPassphrase, setNeedPassphrase] = useState(false);
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");

  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF((x) => ({ ...x, [k]: e.target.value }));
  const savedKey = item?.hasKey && !removeKey && !picked && !pasting;
  const savedPassword = item?.hasPassword && password === null;

  async function attempt(fn: () => Promise<void>) {
    setProblem("");
    setBusy(true);
    try {
      await fn();
    } catch (e) {
      const m = message(e);
      if (/passphrase/i.test(m)) setNeedPassphrase(true);
      setProblem(m);
    } finally {
      setBusy(false);
    }
  }

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const expires = kind === "variable" && expiry.on ? expiresAt(expiry) : null;
    if (expires && Number.isNaN(expires.getTime())) return setProblem("Choose the date and time when it expires.");
    void attempt(async () => {
      const input: ItemInput = {
        ...f, tags: withText(tags, tagText), id: item?.id ?? "", kind, port: Number(f.port) || 0, password, passphrase,
        keyToken: picked?.token ?? "", keyText: pasting ? keyText : "", removeKey,
        expires: expires?.toISOString() ?? null, warnDays: expires ? Number(expiry.warn) : 0,
      };
      onSaved(await api.save(input), picked?.path ?? "");
    });
  };

  const pick = () => attempt(async () => {
    const k = await api.pickKey();
    if (!k) return;
    setPicked(k);
    setPasting(false);
    setRemoveKey(false);
    setPassphrase(null);
    setNeedPassphrase(k.encrypted);
  });

  const show = () => attempt(async () => {
    if (shown) return setShown(false);
    if (savedPassword) setPassword(await api.reveal(item!));
    setShown(true);
  });

  return (
    <Dialog title={item ? `Edit ${item.name}` : "Add item"} onClose={onClose} wide>
      <form onSubmit={submit}>
        <div className="space-y-[18px] px-6 pb-6 pt-4">
          {!item && (
            <Choice wide label="Type" value={kind} onChange={setKind}
              options={[{ value: "server", label: "Server" }, { value: "login", label: "Website login" }, { value: "variable", label: "Variable" }]} />
          )}
          <div className="grid grid-cols-2 gap-4">
            <Field label={kind === "variable" ? "Variable name" : "Name"}>
              <input className={`field ${kind === "variable" ? "font-mono !text-[13px]" : ""}`} data-focus spellCheck={false} autoCapitalize="off" autoCorrect="off" value={f.name} onChange={set("name")} placeholder={examples[kind]} />
            </Field>
            <Field label="Project">
              <input className="field" list="projects" value={f.project} onChange={set("project")} />
            </Field>
            <datalist id="projects">{projects.map((p) => <option key={p} value={p} />)}</datalist>
          </div>
          <EnvChoice value={f.env} onChange={(env) => setF((x) => ({ ...x, env }))} onAdded={onEnvs} />
          <TagInput tags={tags} text={tagText} known={known} onChange={(t, text) => { setTags(t); setTagText(text); }} />

          {kind === "variable" ? null : kind === "login" ? (
            <div className="grid grid-cols-[3fr_2fr] gap-4">
              <Field label="Web address">
                <input className="field font-mono !text-[13px]" value={f.url} onChange={set("url")} placeholder="grafana.example.com" />
              </Field>
              <Field label="Username">
                <input className="field font-mono !text-[13px]" autoComplete="off" value={f.username} onChange={set("username")} />
              </Field>
            </div>
          ) : (
            <>
              <div className="grid grid-cols-[3fr_84px_2fr] gap-4">
                <Field label="Address">
                  <input className="field font-mono !text-[13px]" value={f.host} onChange={set("host")} placeholder="10.0.0.4" />
                </Field>
                <Field label="Port">
                  <input className="field font-mono !text-[13px]" inputMode="numeric" value={f.port} onChange={set("port")} />
                </Field>
                <Field label="Username">
                  <input className="field font-mono !text-[13px]" autoComplete="off" value={f.username} onChange={set("username")} placeholder="ubuntu" />
                </Field>
              </div>
              <div>
                <span className="mb-[6px] block font-medium">Private key</span>
                {savedKey || picked ? (
                  <div className="flex items-center gap-[10px] rounded-[7px] border border-edge py-[9px] pl-[14px] pr-[10px]">
                    <div className="min-w-0 flex-1">
                      <div className="truncate font-medium">{picked ? picked.path.split(/[\\/]/).pop() : "Saved in the vault"}</div>
                      <div className="selectable truncate text-[13px] text-soft">
                        {[picked?.type ?? item?.keyType, picked?.fingerprint ?? item?.keyFingerprint].filter(Boolean).join(", ") || "Protected with a passphrase"}
                      </div>
                    </div>
                    <button type="button" className="btn" onClick={pick}>Replace</button>
                    <button type="button" className="btn" onClick={() => { setPicked(null); setNeedPassphrase(false); if (item?.hasKey) setRemoveKey(true); }}>Remove</button>
                  </div>
                ) : pasting ? (
                  <textarea className="field !h-32 resize-none !py-2 font-mono !text-[12px]" aria-label="Paste the private key" spellCheck={false} autoFocus
                    placeholder="Paste the whole key, including the BEGIN and END lines" value={keyText} onChange={(e) => setKeyText(e.target.value)} />
                ) : (
                  <div className="flex gap-2">
                    <button type="button" className="btn" onClick={pick}>Choose key file</button>
                    <button type="button" className="btn" onClick={() => { setPasting(true); setRemoveKey(false); }}>Paste key</button>
                  </div>
                )}
                {picked && <p className="mt-[6px] text-[13px] text-soft">The original file stays on your disk. Delete it after your first connection.</p>}
              </div>
              {needPassphrase && (
                <Field label="Key passphrase">
                  <input className="field" type="password" autoComplete="off" value={passphrase ?? ""} onChange={(e) => setPassphrase(e.target.value)} />
                </Field>
              )}
            </>
          )}

          <Field label={kind === "server" ? <>Password <span className="font-normal text-soft">(optional)</span></> : kind === "variable" ? "Value" : "Password"}>
            <div className="flex items-start gap-2">
              {kind === "variable" ? (
                // An input would drop the line breaks of a value such as a certificate.
                <textarea className="field !h-[84px] resize-none !py-2 font-mono !text-[13px]" autoComplete="off" autoCapitalize="off" autoCorrect="off" spellCheck={false}
                  style={shown || !password ? undefined : { WebkitTextSecurity: "disc" } as CSSProperties} value={password ?? ""}
                  placeholder={savedPassword ? "Saved. Type to replace it." : ""} onChange={(e) => setPassword(e.target.value)} />
              ) : <input className="field" type={shown ? "text" : "password"} autoComplete="off" value={password ?? ""}
                placeholder={savedPassword ? "Saved. Type to replace it." : ""} onChange={(e) => setPassword(e.target.value)} />}
              {(savedPassword || password) && <button type="button" className="btn !h-[38px]" onClick={show}>{shown ? "Hide" : "Show"}</button>}
              {savedPassword && kind !== "variable" && <button type="button" className="btn !h-[38px]" onClick={() => setPassword("")}>Remove</button>}
            </div>
          </Field>
          {kind === "variable" && <ExpiryFields value={expiry} onChange={setExpiry} />}
          <Problem>{problem}</Problem>
        </div>

        <Footer>
          {asking ? (
            <>
              <span className="flex-1 font-medium">Delete {item!.name}? You can't undo this.</span>
              <button type="button" className="btn !h-[38px]" onClick={() => setAsking(false)}>Keep it</button>
              <button type="button" className="btn btn-danger !h-[38px]" disabled={busy}
                onClick={() => attempt(async () => { await api.remove(item!.id); onDeleted(); })}>Delete</button>
            </>
          ) : (
            <>
              {item && <button type="button" className="btn btn-quiet !h-[38px] !text-danger" onClick={() => setAsking(true)}>Delete</button>}
              <span className="flex-1" />
              <button type="button" className="btn !h-[38px]" onClick={onClose}>Cancel</button>
              <button className="btn btn-main" disabled={busy}>{item ? "Save changes" : `Save ${nouns[kind]}`}</button>
            </>
          )}
        </Footer>
      </form>
    </Dialog>
  );
}
