import { Bell, Check, Pencil, Undo2, X } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { api, message, type Item, type Task } from "./api";
import { Expiring } from "./expiry";
import { away, boxes, clock, DAY, daysFrom, MINUTE, span, useNow, when, whenInside } from "./time";
import { Amount, Dialog, Field, Footer, Problem } from "./ui";

const plan = (t: Pick<Task, "before" | "every">) =>
  `${t.before ? `${span(t.before)} before` : "When it is due"}${t.every ? `, then every ${span(t.every)}` : t.before ? ", and when it is due" : ""}`;

const byDue = (a: Task, b: Task) => a.due.localeCompare(b.due) || a.title.localeCompare(b.title);

/** Until when the reminders of a task are put off, if they are. */
function putOff(t: Task, now: Date): string {
  const d = t.snoozed ? new Date(t.snoozed) : null;
  return !d || d <= now ? "" : daysFrom(now, d) ? whenInside(d, now) : clock(d);
}

/** The reminders that wait for an answer. They never take the focus, because the
    user may be typing in a terminal. */
export function Reminders({ tasks, items, act, onEdit }: { tasks: Task[]; items: Item[]; act: (fn: () => Promise<void>) => void; onEdit: (i: Item) => void }) {
  const now = useNow();
  const ringing = tasks.filter((t) => t.ringing && !t.doneAt).sort(byDue);
  const expiring = items.filter((i) => i.ringing && i.expires).sort((a, b) => a.expires!.localeCompare(b.expires!));
  if (!ringing.length && !expiring.length) return null;
  return (
    <section aria-label="Reminders" className="pointer-events-none fixed bottom-0 right-0 z-20 flex max-h-[85vh] w-[388px] max-w-full flex-col gap-3 overflow-y-auto p-5">
      {ringing.map((t) => {
        const due = new Date(t.due);
        const late = due < now;
        return (
          <div key={t.id} role="alert" className="pointer-events-auto rounded-[10px] border border-edge bg-surface p-4 shadow-[0_12px_32px_rgb(20_23_31/0.22)]">
            <div className="flex items-start gap-3">
              <Bell size={17} strokeWidth={1.8} aria-hidden="true" className={`mt-[2px] shrink-0 ${late ? "text-danger" : "text-link"}`} />
              <div className="min-w-0 flex-1">
                <p className="break-words font-semibold">{t.title}</p>
                <p className={late ? "text-danger" : "text-soft"}>{when(due, now)}, {away(due, now)}</p>
                {t.note && <p className="selectable mt-1 line-clamp-4 whitespace-pre-wrap break-words text-mid">{t.note}</p>}
              </div>
              <button type="button" aria-label={`Hide the reminder for ${t.title}`} title={t.every ? `Hide it. It comes back in ${span(t.every)} or less` : "Hide it"}
                className="-mr-1 -mt-1 rounded-[5px] p-1 text-soft hover:bg-chosen hover:text-ink" onClick={() => act(() => api.hideTask(t.id))}><X size={16} /></button>
            </div>
            <div className="mt-3 flex flex-wrap items-center gap-2">
              <button type="button" className="btn btn-main !h-[34px] !px-3" onClick={() => act(() => api.finishTask(t.id, true))}><Check size={15} aria-hidden="true" />Done</button>
              <span className="ml-auto text-soft">Later:</span>
              {([[5, "5 min"], [15, "15 min"], [60, "1 hour"]] as const).map(([n, label]) => (
                <button key={n} type="button" className="btn btn-quiet !px-[6px]" aria-label={`Remind me again in ${span(n)}`} onClick={() => act(() => api.snoozeTask(t.id, n))}>{label}</button>
              ))}
            </div>
          </div>
        );
      })}
      {expiring.map((i) => <Expiring key={i.id} item={i} now={now} act={act} onEdit={() => onEdit(i)} />)}
    </section>
  );
}

export function TasksPage({ tasks, mac, act, onAdd, onOpen, onEdit }: {
  tasks: Task[]; mac: boolean; act: (fn: () => Promise<void>) => void; onAdd: () => void; onOpen: (t: Task) => void; onEdit: (t: Task) => void;
}) {
  const now = useNow();
  const [allowed, setAllowed] = useState(true);
  const [refused, setRefused] = useState(false);
  useEffect(() => {
    if (!mac) return;
    const check = () => void api.notifications().then(setAllowed, () => {});
    check();
    addEventListener("focus", check); // the user may come back from System Settings
    return () => removeEventListener("focus", check);
  }, [mac, tasks.length]);

  const open = tasks.filter((t) => !t.doneAt).sort(byDue);
  const late = open.filter((t) => new Date(t.due) < now);
  const next = open.filter((t) => new Date(t.due) >= now);
  const groups = [
    { name: "Late", tasks: late },
    { name: "Today", tasks: next.filter((t) => daysFrom(now, new Date(t.due)) === 0) },
    { name: "Later", tasks: next.filter((t) => daysFrom(now, new Date(t.due)) > 0) },
    { name: "Done", tasks: tasks.filter((t) => t.doneAt).sort((a, b) => b.doneAt!.localeCompare(a.doneAt!)) },
  ].filter((g) => g.tasks.length);

  return (
    <>
      <div className="drag flex shrink-0 items-center gap-3 px-8 pb-6 pt-5 max-[960px]:px-5">
        <h1 className="flex-1 text-[20px] font-semibold leading-[38px]">Tasks</h1>
        <button className="btn btn-main" onClick={onAdd}>Add task</button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-8 pb-8 max-[960px]:px-5">
        {!allowed && open.length > 0 && (
          <div className="mb-6 flex items-center gap-4 rounded-[8px] bg-amber-bg px-4 py-3 text-amber">
            <p className="flex-1">
              {refused ? "To see reminders outside this window, open System Settings, Notifications, OpsLocker and allow them."
                : "Reminders show only in this window. Allow notifications to see them while you work in other apps, or when OpsLocker is closed."}
            </p>
            {!refused && <button className="btn" onClick={() => void api.askNotifications().then((ok) => { setAllowed(ok); setRefused(!ok); }, () => setRefused(true))}>Allow notifications</button>}
          </div>
        )}
        {tasks.length === 0 ? (
          <div className="mx-auto mt-[14vh] max-w-[380px]">
            <h2 className="text-[20px] font-semibold leading-7">Add your first task</h2>
            <p className="mb-5 mt-1 text-soft">Such as “Start the VM” on Monday at 09:00. OpsLocker reminds you before the time, and again until you mark it as done.</p>
            <button className="btn btn-main" onClick={onAdd}>Add task</button>
          </div>
        ) : groups.map((g) => (
          <section key={g.name} className="mb-6">
            <h2 className="mb-[10px] text-[16px] font-semibold leading-6">{g.name}</h2>
            <ul className="overflow-hidden rounded-[8px] border border-line" aria-label={g.name}>
              {g.tasks.map((t) => <Row key={t.id} task={t} now={now} act={act} onOpen={() => onOpen(t)} onEdit={() => onEdit(t)} />)}
            </ul>
          </section>
        ))}
      </div>
    </>
  );
}

function Row({ task: t, now, act, onOpen, onEdit }: { task: Task; now: Date; act: (fn: () => Promise<void>) => void; onOpen: () => void; onEdit: () => void }) {
  const due = new Date(t.due);
  const done = !!t.doneAt;
  const late = !done && due < now;
  const snoozed = putOff(t, now);
  return (
    <li className="group relative flex min-h-14 items-center gap-3 px-4 py-2 hover:bg-hover [&:not(:last-child)]:border-b [&:not(:last-child)]:border-line">
      <div className="min-w-0 flex-1">
        {/* The button covers the whole row, below the other buttons. */}
        <button type="button" title={t.title} aria-label={`Show ${t.title}`} onClick={onOpen}
          className={`block w-full truncate text-left font-medium after:absolute after:inset-0 focus-visible:!outline-none focus-visible:after:outline-2 focus-visible:after:-outline-offset-2 focus-visible:after:outline-link ${done ? "text-soft line-through" : ""}`}>{t.title}</button>
        {t.note && <p className="truncate text-[13px] leading-[18px] text-soft" title={t.note}>{t.note}</p>}
      </div>
      <div className="w-[264px] shrink-0 max-[960px]:w-[180px]">
        {done ? <p className="text-soft">Done {whenInside(new Date(t.doneAt!), now)}</p> : (
          <>
            <p className={`truncate ${late ? "text-danger" : ""}`}>{when(due, now)}{late && `, ${away(due, now)}`}</p>
            <p className="truncate text-[13px] leading-[18px] text-soft" title={plan(t)}>{snoozed ? `Put off until ${snoozed}` : plan(t)}</p>
          </>
        )}
      </div>
      <div className="relative z-[1] flex shrink-0 items-center justify-end gap-1">
        {done ? (
          <>
            <button type="button" className="btn btn-quiet" onClick={() => act(() => api.deleteTask(t.id))} aria-label={`Delete ${t.title}`}>Delete</button>
            <button type="button" className="btn btn-quiet" onClick={() => act(() => api.finishTask(t.id, false))} aria-label={`${t.title} is not done`}><Undo2 size={15} aria-hidden="true" />Not done</button>
          </>
        ) : (
          <>
            <button type="button" aria-label={`Edit ${t.title}`} title="Edit" onClick={onEdit} className="btn btn-quiet !px-[9px]"><Pencil size={15} strokeWidth={1.7} /></button>
            <button type="button" className="btn ml-1" aria-label={`Mark ${t.title} as done`} onClick={() => act(() => api.finishTask(t.id, true))}><Check size={15} aria-hidden="true" />Done</button>
          </>
        )}
      </div>
    </li>
  );
}

/** All the details of a task, to read. */
export function TaskView({ task: t, act, onClose, onEdit }: { task: Task; act: (fn: () => Promise<void>) => void; onClose: () => void; onEdit: () => void }) {
  const now = useNow();
  const due = new Date(t.due);
  const done = !!t.doneAt;
  const late = !done && due < now;
  const snoozed = putOff(t, now);
  const finish = (yes: boolean) => { onClose(); act(() => api.finishTask(t.id, yes)); };
  return (
    <Dialog title={t.title} onClose={onClose}>
      {/* The focus is on the first line and not on a button, or a long note would open at its end. */}
      <dl className="grid grid-cols-[96px_minmax(0,1fr)] gap-x-4 gap-y-3 px-6 pb-6 pt-4 [&>dt]:text-soft">
        <dt>Due</dt>
        <dd data-focus tabIndex={-1} className={`!outline-none ${late ? "text-danger" : ""}`}>{when(due, now)}{!done && `, ${away(due, now)}`}</dd>
        {done ? <><dt>Done</dt><dd>{when(new Date(t.doneAt!), now)}</dd></> : (
          <><dt>Reminders</dt><dd>{plan(t)}{snoozed && <span className="block text-soft">Put off until {snoozed}</span>}</dd></>
        )}
        <dt>Note</dt>
        <dd className={t.note ? "selectable whitespace-pre-wrap break-words" : "text-soft"}>{t.note || "No note"}</dd>
      </dl>
      <Footer>
        <button type="button" className="btn mr-auto !h-[38px]" onClick={onClose}>Close</button>
        {done ? <button type="button" className="btn !h-[38px]" onClick={() => finish(false)}><Undo2 size={15} aria-hidden="true" />Not done</button> : (
          <>
            <button type="button" className="btn !h-[38px]" onClick={onEdit}><Pencil size={15} strokeWidth={1.7} aria-hidden="true" />Edit</button>
            <button type="button" className="btn btn-main" onClick={() => finish(true)}><Check size={15} aria-hidden="true" />Done</button>
          </>
        )}
      </Footer>
    </Dialog>
  );
}

export function TaskForm({ task, onClose, onSaved }: { task: Task | null; onClose: () => void; onSaved: (text: string) => void }) {
  const [first] = useState(() => {
    if (task) return new Date(task.due);
    const d = new Date();
    return new Date(d.getFullYear(), d.getMonth(), d.getDate() + 1, 9);
  });
  const [title, setTitle] = useState(task?.title ?? "");
  const [note, setNote] = useState(task?.note ?? "");
  const [date, setDate] = useState(boxes(first).date);
  const [time, setTime] = useState(boxes(first).time);
  const [before, setBefore] = useState(String(task?.before ?? 30));
  const [every, setEvery] = useState(String(task?.every ?? 15));
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const now = useNow();

  const due = new Date(`${date}T${time}`); // in the local time zone
  const valid = !Number.isNaN(due.getTime());
  const start = valid ? new Date(due.getTime() - Number(before) * MINUTE) : null;
  const summary = !start || Number.isNaN(start.getTime()) ? ""
    : due <= now ? "That time has passed."
    : `First reminder ${start <= now ? "soon" : whenInside(start, now)}${Number(every) ? `, then every ${span(Number(every))} until you mark it as done` : Number(before) ? ", and again when it is due" : ""}.`;

  async function attempt(fn: () => Promise<void>, done: string) {
    setProblem("");
    setBusy(true);
    try { await fn(); onSaved(done); } catch (e) { setProblem(message(e)); setBusy(false); }
  }
  function submit(e: FormEvent) {
    e.preventDefault();
    if (!valid) return setProblem("Choose a date and time.");
    void attempt(() => api.saveTask({ id: task?.id ?? "", title, note, due: due.toISOString(), before: Number(before), every: Number(every) }), "Saved.");
  }

  return (
    <Dialog title={task ? "Edit task" : "New task"} onClose={onClose}>
      <form onSubmit={submit}>
        <div className="space-y-5 px-6 pb-6 pt-4">
          <Field label="What to do"><input data-focus className="field" maxLength={120} value={title} placeholder="Start the VM" onChange={(e) => setTitle(e.target.value)} /></Field>
          <div className="grid grid-cols-2 gap-4">
            <Field label="Date"><input className="field" type="date" required value={date} placeholder="2026-12-28" onChange={(e) => setDate(e.target.value)} /></Field>
            <Field label="Time"><input className="field" type="time" required value={time} placeholder="09:00" onChange={(e) => setTime(e.target.value)} /></Field>
          </div>
          <div>
            <div className="grid grid-cols-2 gap-4">
              <Amount unit="minutes" label="First reminder" value={before} choices={[0, 5, 10, 15, 30, 60, DAY]} name={(n) => (n ? `${span(n)} before` : "When it is due")} max={7 * DAY} onChange={setBefore} />
              <Amount unit="minutes" label="Repeat until done" value={every} choices={[0, 5, 10, 15, 30, 60]} name={(n) => (n ? `Every ${span(n)}` : "Don't repeat")} max={DAY} onChange={setEvery} />
            </div>
            {summary && <p role="status" className="mt-2 text-[13px] text-soft">{summary}</p>}
          </div>
          <Field label="Note"><textarea className="field !h-[76px] resize-none !py-2" maxLength={2000} value={note} onChange={(e) => setNote(e.target.value)} /></Field>
          <Problem>{problem}</Problem>
        </div>
        <Footer>
          {task && <button type="button" className="btn btn-quiet mr-auto !text-danger" disabled={busy} onClick={() => attempt(() => api.deleteTask(task.id), "Deleted.")}>Delete</button>}
          <button type="button" className="btn !h-[38px]" onClick={onClose}>Cancel</button>
          <button className="btn btn-main" disabled={busy || !title.trim()}>{task ? "Save changes" : "Save task"}</button>
        </Footer>
      </form>
    </Dialog>
  );
}
