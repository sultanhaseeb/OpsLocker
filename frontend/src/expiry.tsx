import { Bell } from "lucide-react";
import { api, type Item } from "./api";
import { useEnv } from "./envs";
import { boxes, DAY, daysFrom, MINUTE, useNow, when, whenInside } from "./time";
import { Amount, Field } from "./ui";

const days = (n: number) => `${n} day${n === 1 ? "" : "s"}`;

/** Such as "Expires in 3 days". */
function expiryText(at: Date, now: Date): string {
  const n = daysFrom(now, at);
  if (at <= now) return n === 0 ? "Expired today" : n === -1 ? "Expired yesterday" : `Expired ${days(-n)} ago`;
  return n === 0 ? "Expires today" : n === 1 ? "Expires tomorrow" : `Expires in ${days(n)}`;
}

/** The date in the list. It gets a colour once the reminders begin. */
export function Expires({ item, className = "" }: { item: Item; className?: string }) {
  const now = useNow();
  if (!item.expires) return null;
  const at = new Date(item.expires);
  const soon = at.getTime() - item.warnDays * DAY * MINUTE <= now.getTime();
  return <span title={when(at, now)} className={`block truncate text-[13px] leading-[18px] ${at <= now ? "font-medium text-danger" : soon ? "font-medium text-amber" : "text-soft"} ${className}`}>{expiryText(at, now)}</span>;
}

/** What the form holds. The numbers are text while the user types. */
export interface ExpiryInput { on: boolean; date: string; time: string; warn: string }

export function firstExpiry(item: Item | null): ExpiryInput {
  const d = new Date();
  const at = item?.expires ? new Date(item.expires) : new Date(d.getFullYear(), d.getMonth(), d.getDate() + 30, 9);
  return { on: !!item?.expires, ...boxes(at), warn: String(item?.expires ? item.warnDays : 2) };
}

export const expiresAt = (e: ExpiryInput) => new Date(`${e.date}T${e.time}`); // in the local time zone

export function ExpiryFields({ value: e, onChange }: { value: ExpiryInput; onChange: (e: ExpiryInput) => void }) {
  const now = useNow();
  const at = expiresAt(e);
  const warn = Number(e.warn);
  const first = new Date(at);
  first.setDate(first.getDate() - warn);
  const summary = Number.isNaN(first.getTime()) ? ""
    : at <= now ? "That time has passed."
    : warn === 0 ? `Reminds you ${whenInside(at, now)}.`
    : first <= now ? "Reminds you every day until it expires."
    : `First reminder ${whenInside(first, now)}, then every day until it expires.`;
  return (
    <div>
      <label className="flex w-fit items-center gap-[10px]">
        <input type="checkbox" className="size-4 accent-accent" checked={e.on} onChange={(x) => onChange({ ...e, on: x.target.checked })} />
        <span className="font-medium">This value expires</span>
      </label>
      {e.on && (
        <>
          <div className="mt-3 grid grid-cols-[1fr_1fr_1.3fr] gap-4">
            <Field label="Date"><input className="field" type="date" required value={e.date} placeholder="2026-12-28" onChange={(x) => onChange({ ...e, date: x.target.value })} /></Field>
            <Field label="Time"><input className="field" type="time" required value={e.time} placeholder="09:00" onChange={(x) => onChange({ ...e, time: x.target.value })} /></Field>
            <Amount label="First reminder" unit="days" value={e.warn} choices={[0, 1, 2, 3, 7, 14, 30]} name={(n) => (n ? `${days(n)} before` : "When it expires")} max={90} onChange={(v) => onChange({ ...e, warn: v })} />
          </div>
          {summary && <p role="status" className="mt-2 text-[13px] text-soft">{summary}</p>}
        </>
      )}
    </div>
  );
}

/** The reminder about a variable, in the same corner as those of the tasks. */
export function Expiring({ item: i, now, act, onEdit }: { item: Item; now: Date; act: (fn: () => Promise<void>) => void; onEdit: () => void }) {
  const at = new Date(i.expires!);
  const env = useEnv(i.env);
  const over = at <= now;
  return (
    <div role="alert" className="pointer-events-auto rounded-[10px] border border-edge bg-surface p-4 shadow-[0_12px_32px_rgb(20_23_31/0.22)]">
      <div className="flex items-start gap-3">
        <Bell size={17} strokeWidth={1.8} aria-hidden="true" className={`mt-[2px] shrink-0 ${over ? "text-danger" : "text-link"}`} />
        <div className="min-w-0 flex-1">
          <p className="break-words font-semibold">{i.name}</p>
          <p className={over ? "text-danger" : "text-soft"}>{Math.abs(daysFrom(now, at)) > 1 ? `${expiryText(at, now)}, ${when(at, now)}` : `${over ? "Expired" : "Expires"} ${whenInside(at, now)}`}</p>
          {(i.project || env) && <p className="truncate text-mid">{[i.project, env?.name].filter(Boolean).join(", ")}</p>}
        </div>
      </div>
      <div className="mt-3 flex items-center gap-2">
        <button type="button" className="btn btn-main !h-[34px] !px-3" aria-label={`Update ${i.name}`} onClick={onEdit}>Update it</button>
        <button type="button" className="btn" aria-label={`Hide the reminder for ${i.name}`} onClick={() => act(() => api.hideExpiry(i.id))}>{over ? "OK" : "Not now"}</button>
      </div>
    </div>
  );
}
