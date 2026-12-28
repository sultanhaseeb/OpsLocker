import { Search, X } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, message, secretOf, type AppState, type ConnectResult, type Env, type Item, type Kind, type Task } from "./api";
import { Confirm } from "./confirm";
import { Envs } from "./envs";
import { HostQuestion } from "./HostQuestion";
import { ItemForm } from "./ItemForm";
import { ItemRow } from "./ItemRow";
import { LockScreen } from "./LockScreen";
import { RecoveryDialog } from "./recovery";
import { addSession, keepSessions, pump, removeSession, useSessions } from "./sessions";
import { Select } from "./Select";
import { Settings } from "./Settings";
import { TagFilter } from "./tags";
import { Reminders, TaskForm, TasksPage, TaskView } from "./tasks";
import { TerminalView } from "./TerminalView";
import { Choice, Logo } from "./ui";

const EVERYTHING = "\0all"; // not a name that a project can have
const TASKS = "\0tasks"; // not the ID of a session
const none: Env[] = [];

export function App() {
  const [state, setState] = useState<AppState | null>(null);
  const [items, setItems] = useState<Item[]>([]);
  const [tasks, setTasks] = useState<Task[]>([]);
  const [taskForm, setTaskForm] = useState<{ task: Task | null } | null>(null);
  const [shown, setShown] = useState(""); // the ID of the task to read
  const [project, setProject] = useState(EVERYTHING);
  const [kind, setKind] = useState<Kind | "any">("any");
  const [env, setEnv] = useState("any");
  const [picked, setTags] = useState<string[]>([]);
  const [query, setQuery] = useState("");
  const [wanted, setView] = useState(""); // a session's ID, TASKS, or empty for the list
  const [form, setForm] = useState<{ item: Item | null } | null>(null);
  const [settings, setSettings] = useState(false);
  const [offer, setOffer] = useState(false); // of a recovery key, for a new profile
  const [question, setQuestion] = useState<{ item: Item; q: ConnectResult } | null>(null);
  const [connecting, setConnecting] = useState<string[]>([]);
  const [note, setNote] = useState<{ text: string; bad?: boolean; stay?: boolean } | null>(null);
  const search = useRef<HTMLInputElement>(null);
  const sessions = useSessions();
  const terminal = sessions.some((x) => x.id === wanted);
  const view = terminal || wanted === TASKS ? wanted : ""; // it can be closed from elsewhere

  const refresh = useCallback(async () => {
    const s = await api.state();
    if (s.unlocked) keepSessions(s.profile);
    setItems(s.unlocked ? await api.list() : []);
    setTasks(s.unlocked ? await api.tasks() : []);
    setState(s);
  }, []);

  const say = useCallback((text: string, more?: { bad?: boolean; stay?: boolean }) => { if (text) setNote({ text, ...more }); }, []);
  const attempt = useCallback(async (fn: () => Promise<void>) => {
    try { await fn(); } catch (e) { say(message(e), { bad: true }); }
  }, [say]);
  const act = useCallback((fn: () => Promise<void>) => void attempt(fn).then(refresh), [attempt, refresh]);

  useEffect(() => {
    void refresh();
    void pump();
    const off = api.onLocked(() => {
      // Leave nothing from the vault on the page.
      setItems([]); setTasks([]); setTaskForm(null); setShown(""); setForm(null); setSettings(false); setOffer(false); setQuestion(null); setNote(null); setQuery("");
      setProject(EVERYTHING); setKind("any"); setEnv("any"); setTags([]);
      void refresh();
    });
    const offTasks = api.onTasks(() => void refresh());
    let last = 0;
    const active = () => {
      if (Date.now() - last < 10_000) return;
      last = Date.now();
      void api.touch().catch(() => {});
    };
    const kinds = ["pointermove", "pointerdown", "keydown", "wheel"] as const;
    kinds.forEach((k) => addEventListener(k, active, { passive: true, capture: true }));
    return () => { off(); offTasks(); kinds.forEach((k) => removeEventListener(k, active, { capture: true })); };
  }, [refresh]);

  const unlocked = !!state?.unlocked;
  const envs = state?.envs ?? none;
  const reading = tasks.find((t) => t.id === shown);
  const profile = state?.profiles.find((p) => p.id === state.profile);
  const mac = state?.platform === "darwin";

  useEffect(() => {
    if (!note || note.stay) return;
    const t = setTimeout(() => setNote(null), note.bad ? 9000 : 5000);
    return () => clearTimeout(t);
  }, [note]);

  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      const mod = mac ? e.metaKey : e.ctrlKey && (e.shiftKey || !terminal); // Ctrl+K belongs to an open terminal
      if (!unlocked || !mod || document.querySelector("dialog[open]")) return;
      if (e.key.toLowerCase() === "k") { e.preventDefault(); setView(""); setTimeout(() => search.current?.select()); }
      if (e.key.toLowerCase() === "l") { e.preventDefault(); void api.lock(); }
    };
    addEventListener("keydown", key, true);
    return () => removeEventListener("keydown", key, true);
  }, [mac, unlocked, terminal]);

  const projects = useMemo(() => [...new Set(items.map((i) => i.project))].sort((a, b) => (a === "" ? 1 : b === "" ? -1 : a.localeCompare(b))), [items]);
  const chosen = project !== EVERYTHING && !projects.includes(project) ? EVERYTHING : project;
  const filter = envs.some((e) => e.id === env) ? env : "any";
  const known = useMemo(() => [...new Set(items.flatMap((i) => i.tags))].sort((a, b) => a.localeCompare(b)), [items]);
  const tags = useMemo(() => picked.filter((t) => known.includes(t)), [picked, known]);
  const found = useMemo(() => {
    const place = (id: string) => { const n = envs.findIndex((e) => e.id === id); return n < 0 ? envs.length : n; };
    const words = query.toLowerCase().split(/\s+/).filter(Boolean);
    return items
      .filter((i) => (chosen === EVERYTHING || i.project === chosen) && (kind === "any" || i.kind === kind) && (filter === "any" || i.env === filter) && tags.every((t) => i.tags.includes(t)))
      .filter((i) => {
        const text = `${i.name} ${i.project} ${envs[place(i.env)]?.name ?? ""} ${i.tags.join(" ")} ${i.host} ${i.url} ${i.username}`.toLowerCase();
        return words.every((w) => text.includes(w));
      })
      .sort((a, b) => projects.indexOf(a.project) - projects.indexOf(b.project) || place(a.env) - place(b.env) || a.name.localeCompare(b.name) || a.tags.join().localeCompare(b.tags.join()));
  }, [items, chosen, kind, filter, tags, query, projects, envs]);
  // Offer only the tags that still lead somewhere, and the chosen ones first.
  const offered = useMemo(() => known
    .map((name) => ({ name, count: found.filter((i) => i.tags.includes(name)).length }))
    .filter((t) => t.count > 0 || tags.includes(t.name))
    .sort((a, b) => Number(tags.includes(b.name)) - Number(tags.includes(a.name))), [known, found, tags]);
  const groups = projects.map((p) => ({ name: p, items: found.filter((i) => i.project === p) })).filter((g) => g.items.length);

  async function connect(item: Item, accept = "") {
    setQuestion(null);
    setConnecting((c) => [...c, item.id]);
    try {
      const r = await api.connect(item, accept, 110, 32);
      if (r.question) return setQuestion({ item, q: r });
      addSession(r.session, state!.profile, item);
      setView(r.session);
    } catch (e) {
      say(message(e), { bad: true });
    } finally {
      setConnecting((c) => c.filter((x) => x !== item.id));
    }
  }

  const live = (item: Item) => sessions.find((s) => s.item.id === item.id && !s.ended);
  const go = (item: Item) => {
    if (item.kind === "login") return attempt(() => api.openURL(item.id));
    if (item.kind === "variable") return copy(item);
    const s = live(item);
    return s ? setView(s.id) : connect(item);
  };
  const copy = (item: Item) => attempt(async () => {
    await api.copyPassword(item);
    say(`${secretOf(item) === "value" ? "Value" : "Password"} copied. The clipboard clears in ${state!.prefs.clipboardSeconds} seconds.`);
  });
  const close = (id: string) => { removeSession(id); if (view === id) setView(""); };
  const pick = (p: string, k: Kind | "any") => { setProject(p); setKind(k); setView(""); };
  const reset = () => { setProject(EVERYTHING); setEnv("any"); setTags([]); };
  const waiting = tasks.filter((t) => !t.doneAt).length;
  const nav = (on: boolean) => `flex w-full items-center gap-2 rounded-[6px] px-[10px] py-2 text-left focus-visible:-outline-offset-2 ${on ? "bg-chosen font-medium" : "hover:bg-chosen/60"}`;
  const all = !view && chosen === EVERYTHING;

  if (!state) return null;
  return (
    <Envs.Provider value={envs}>
      {!unlocked && <LockScreen key={state.profile} state={state} terminals={sessions.filter((s) => !s.ended)} onOpen={(how) => {
        if (how === "created") setOffer(true);
        if (how === "recovered") say("Your new master password is set. The recovery key stays the same.");
        void refresh();
      }} onRefresh={refresh} onNote={(t) => say(t, { bad: true })} />}
      {/* Terminals stay alive behind the lock screen, but hidden and out of reach. */}
      <div className={unlocked ? "flex h-full" : "hidden"} inert={!unlocked}>
        <aside className="flex w-[232px] shrink-0 flex-col border-r border-line bg-side">
          <div className={`drag flex shrink-0 items-center gap-[10px] px-5 pb-6 ${mac ? "pt-12" : "pt-5"}`}>
            <Logo size={26} />
            <div className="min-w-0">
              <div className="text-[16px] font-semibold">OpsLocker</div>
              <div className="truncate text-[13px] leading-[18px] text-soft" title={profile?.name}>{profile?.name}</div>
            </div>
          </div>
          <nav className="min-h-0 flex-1 space-y-6 overflow-y-auto px-3 pb-4">
            <div className="space-y-[2px]">
              {([["any", "All items"], ["server", "Servers"], ["login", "Logins"], ["variable", "Variables"]] as const).map(([k, label]) => (
                <button key={k} aria-current={all && kind === k ? "page" : undefined} className={nav(all && kind === k)} onClick={() => pick(EVERYTHING, k)}>
                  <span className="flex-1">{label}</span>
                  <span className="font-normal tabular-nums text-soft">{k === "any" ? items.length : items.filter((i) => i.kind === k).length}</span>
                </button>
              ))}
              <button aria-current={view === TASKS ? "page" : undefined} className={nav(view === TASKS)} onClick={() => setView(TASKS)}>
                <span className="flex-1">Tasks</span>
                {tasks.some((t) => t.ringing) && <span className="size-2 rounded-full bg-link" role="img" aria-label="A reminder is waiting" />}
                <span className="font-normal tabular-nums text-soft">{waiting}</span>
              </button>
            </div>
            {projects.some(Boolean) && (
              <div className="space-y-[2px]">
                <h2 className="px-[10px] pb-1 text-[13px] font-medium text-soft">Projects</h2>
                {projects.map((p) => (
                  <button key={p} aria-current={!view && chosen === p ? "page" : undefined} className={nav(!view && chosen === p)} onClick={() => pick(p, "any")}>
                    <span className="flex-1 truncate">{p || "No project"}</span>
                    <span className="font-normal tabular-nums text-soft">{items.filter((i) => i.project === p).length}</span>
                  </button>
                ))}
              </div>
            )}
            {sessions.length > 0 && (
              <div className="space-y-[2px]">
                <h2 className="px-[10px] pb-1 text-[13px] font-medium text-soft">Open terminals</h2>
                {sessions.map((s) => (
                  <div key={s.id} className={`${nav(view === s.id)} !py-0 !pr-1`}>
                    <button className="flex min-w-0 flex-1 items-center gap-[9px] py-2 text-left" onClick={() => setView(s.id)}>
                      <span aria-hidden="true" className={`size-2 shrink-0 rounded-full ${s.ended ? "border border-soft" : "bg-live-dot"}`} />
                      <span className="truncate">{s.item.name}</span>
                      {s.ended && <span className="font-normal text-soft">ended</span>}
                    </button>
                    <button aria-label={`Close terminal for ${s.item.name}`} title="Close" className="rounded-[5px] p-[5px] text-soft hover:bg-chosen hover:text-ink" onClick={() => close(s.id)}><X size={14} /></button>
                  </div>
                ))}
              </div>
            )}
          </nav>
          <div className="mx-3 shrink-0 space-y-[2px] border-t border-line pb-3 pt-2">
            <button className={nav(false)} onClick={() => setSettings(true)}>Settings</button>
            <button className={nav(false)} onClick={() => api.lock()}>Switch profile</button>
            <button className={nav(false)} onClick={() => api.lock()}><span className="flex-1">Lock</span><span className="text-soft">{mac ? "⌘L" : "Ctrl+L"}</span></button>
          </div>
        </aside>

        <main className="relative min-w-0 flex-1 bg-surface">
          <div className={`flex h-full flex-col ${view ? "invisible" : ""}`} inert={!!view}>
            <div className="drag flex shrink-0 items-center gap-3 px-8 pb-6 pt-5 max-[960px]:px-5">
              <div className="relative min-w-0 flex-1">
                <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-soft" />
                <input ref={search} autoFocus className="field !pl-9 !pr-16 max-[960px]:!pr-3" aria-label="Search" value={query} spellCheck={false}
                  placeholder="Search this profile" onChange={(e) => setQuery(e.target.value)}
                  onKeyDown={(e) => { if (e.key === "Enter" && query && found[0]) go(found[0]); if (e.key === "Escape") setQuery(""); }} />
                <span aria-hidden="true" className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-soft max-[960px]:hidden">{mac ? "⌘K" : "Ctrl+K"}</span>
              </div>
              {envs.length > 0 && (envs.reduce((n, e) => n + e.name.length, 0) <= 20 && envs.length <= 3 ? (
                <Choice label="Environment" value={filter} onChange={setEnv} options={[{ value: "any", label: "All" }, ...envs.map((e) => ({ value: e.id, label: e.name }))]} />
              ) : (
                <div className="w-[180px] shrink-0">
                  <Select label="Environment" value={filter} onChange={setEnv} options={[{ value: "any", label: "All environments" }, ...envs.map((e) => ({ value: e.id, label: e.name }))]} />
                </div>
              ))}
              <button className="btn btn-main" onClick={() => setForm({ item: null })}>Add item</button>
            </div>
            {(projects.some(Boolean) || known.length > 0) && (
              <div className="-mt-4 flex max-h-[88px] shrink-0 items-start gap-3 overflow-y-auto px-8 pb-5 pt-1 max-[960px]:px-5">
                {projects.some(Boolean) && (
                  <Select small label="Project" value={chosen} on={chosen !== EVERYTHING} onChange={setProject}
                    options={[{ value: EVERYTHING, label: "All projects", count: items.length },
                      ...projects.map((p) => ({ value: p, label: p || "No project", count: items.filter((i) => i.project === p).length }))]} />
                )}
                <TagFilter tags={offered} chosen={tags} onChange={setTags} />
                {(chosen !== EVERYTHING || filter !== "any" || tags.length > 0) && <button className="h-[30px] shrink-0 text-link hover:underline" onClick={reset}>Clear filters</button>}
              </div>
            )}
            <div className="min-h-0 flex-1 overflow-y-auto px-8 pb-8 max-[960px]:px-5">
              {items.length === 0 ? (
                <div className="mx-auto mt-[14vh] max-w-[380px]">
                  <h1 className="text-[20px] font-semibold leading-7">Add your first server</h1>
                  <p className="mb-5 mt-1 text-soft">Save its address with a PEM key or password, then connect with one click. You can also save website logins and variables.</p>
                  <button className="btn btn-main" onClick={() => setForm({ item: null })}>Add item</button>
                </div>
              ) : found.length === 0 ? (
                <p className="mt-6 text-soft">Nothing matches. <button className="text-link hover:underline" onClick={() => { setQuery(""); reset(); setKind("any"); }}>Show all items</button></p>
              ) : (
                groups.map((g) => (
                  <section key={g.name} className="mb-6">
                    <h2 className="mb-[10px] text-[16px] font-semibold leading-6">{g.name || "No project"}</h2>
                    <div className="overflow-hidden rounded-[8px] border border-line">
                      <table className="w-full table-fixed border-separate border-spacing-0" aria-label={g.name || "No project"}>
                        <colgroup><col className="w-[25%] max-[960px]:w-auto" /><col className="max-[960px]:hidden" /><col className="w-[112px]" /><col className="w-[288px] max-[960px]:w-[196px]" /></colgroup>
                        <tbody>
                          {g.items.map((i) => (
                            <ItemRow key={i.id} item={i} first={!!query && i === found[0]} busy={connecting.includes(i.id)} live={!!live(i)}
                              onGo={() => go(i)} onCopy={() => copy(i)} onEdit={() => setForm({ item: i })} />
                          ))}
                        </tbody>
                      </table>
                    </div>
                  </section>
                ))
              )}
            </div>
          </div>
          {view === TASKS && (
            <div className="absolute inset-0 flex flex-col bg-surface">
              <TasksPage tasks={tasks} mac={mac} act={act} onAdd={() => setTaskForm({ task: null })} onOpen={(t) => setShown(t.id)} onEdit={(task) => setTaskForm({ task })} />
            </div>
          )}
          {sessions.map((s) => (
            <TerminalView key={s.id} session={s} visible={unlocked && view === s.id} mac={mac} onClose={() => close(s.id)}
              onAnother={() => connect(items.find((i) => i.id === s.item.id) ?? s.item)}
              onReconnect={() => { close(s.id); void connect(items.find((i) => i.id === s.item.id) ?? s.item); }} />
          ))}
          {note && (
            <div role={note.bad ? "alert" : "status"} className={`absolute bottom-5 left-1/2 flex w-max max-w-[88%] -translate-x-1/2 items-start gap-3 rounded-[8px] px-4 py-3 text-white shadow-[0_8px_24px_rgb(20_23_31/0.24)] ${note.bad ? "bg-[#b42a1f]" : "border border-white/15 bg-[#262c36]"}`}>
              <span className="selectable">{note.text}</span>
              <button aria-label="Dismiss" className="mt-[2px]" onClick={() => setNote(null)}><X size={16} /></button>
            </div>
          )}
        </main>

        <Reminders tasks={tasks} items={items} act={act} onEdit={(item) => setForm({ item })} />
        {reading && <TaskView task={reading} act={act} onClose={() => setShown("")} onEdit={() => { setShown(""); setTaskForm({ task: reading }); }} />}
        {taskForm && <TaskForm key={taskForm.task?.id ?? "new"} task={taskForm.task} onClose={() => setTaskForm(null)} onSaved={(text) => {
          setTaskForm(null);
          void refresh();
          say(text);
          if (mac) void api.askNotifications().catch(() => {}); // macOS shows its question only the first time
        }} />}
        {form && (
          <ItemForm key={form.item?.id ?? "new"} item={form.item} start={kind === "any" ? "server" : kind} projects={projects.filter(Boolean)} known={known} onEnvs={refresh} project={chosen === EVERYTHING ? "" : chosen}
            onClose={() => setForm(null)}
            onDeleted={() => { setForm(null); void refresh(); say("Deleted."); }}
            onSaved={(i, keyPath) => {
              setForm(null);
              void refresh();
              if (i.expires && mac) void api.askNotifications().catch(() => {});
              if (keyPath) say(`Saved. The original key at ${keyPath} is still unprotected. Test the connection to ${i.name}, then delete that file.`, { stay: true });
              else say("Saved.");
            }} />
        )}
        {offer && unlocked && <RecoveryDialog first profile={profile?.name ?? ""} has={state.recovery} seconds={state.prefs.clipboardSeconds} onClose={() => setOffer(false)}
          onSaved={(text) => { setOffer(false); void refresh(); say(text, { stay: true }); }} />}
        {settings && <Settings state={state} profile={profile?.name ?? ""} count={(id) => items.filter((i) => i.env === id).length} onClose={() => setSettings(false)} onChanged={refresh} say={say}
          onDeleted={() => { keepSessions(""); void refresh(); }} />}
        {question && (
          <HostQuestion key={question.q.question} item={question.item} q={question.q} onCancel={() => setQuestion(null)}
            onTrust={() => connect(question.item, question.q.fingerprint)}
            onForget={() => attempt(async () => { await api.forgetHost(question.item.id); await connect(question.item); })} />
        )}
        <Confirm />
      </div>
    </Envs.Provider>
  );
}
