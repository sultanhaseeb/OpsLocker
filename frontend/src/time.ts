import { useEffect, useState } from "react";

export const MINUTE = 60_000;
export const DAY = 24 * 60;

/** The time now, renewed often enough for "in 5 minutes" to stay true. */
export function useNow(): Date {
  const [now, set] = useState(() => new Date());
  useEffect(() => {
    const t = setInterval(() => set(new Date()), 10_000);
    return () => clearInterval(t);
  }, []);
  return now;
}

export const span = (minutes: number): string => {
  for (const [size, name] of [[DAY, "day"], [60, "hour"]] as const) {
    if (minutes >= size && minutes % size === 0) return `${minutes / size} ${name}${minutes === size ? "" : "s"}`;
  }
  return `${minutes} minute${minutes === 1 ? "" : "s"}`;
};

export const clock = (d: Date) => d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
export const daysFrom = (now: Date, d: Date) => Math.round((midnight(d) - midnight(now)) / (DAY * MINUTE));

/** Such as "Today at 09:00" or "Mon 28 Dec at 09:00". */
export function when(d: Date, now: Date): string {
  const days = daysFrom(now, d);
  const day = days === 0 ? "Today" : days === 1 ? "Tomorrow" : days === -1 ? "Yesterday"
    : d.toLocaleDateString(undefined, { weekday: "short", day: "numeric", month: "short", year: d.getFullYear() === now.getFullYear() ? undefined : "numeric" });
  return `${day} at ${clock(d)}`;
}

/** The same inside a sentence, such as "today at 09:00". */
export const whenInside = (d: Date, now: Date) => when(d, now).replace(/^(Today|Tomorrow|Yesterday)/, (x) => x.toLowerCase());

/** Such as "in 25 minutes" or "2 hours late". Whole units are enough here. */
export function away(d: Date, now: Date): string {
  const minutes = Math.round((d.getTime() - now.getTime()) / MINUTE);
  const n = Math.abs(minutes);
  if (n === 0) return "now";
  const text = span(n < 60 ? n : n < DAY ? Math.floor(n / 60) * 60 : Math.floor(n / DAY) * DAY);
  return minutes > 0 ? `in ${text}` : `${text} late`;
}

const two = (n: number) => String(n).padStart(2, "0");

/** What a date box and a time box show, in the local time zone. */
export const boxes = (d: Date) => ({ date: `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`, time: `${two(d.getHours())}:${two(d.getMinutes())}` });
