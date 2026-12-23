import { FitAddon } from "@xterm/addon-fit";
import { Terminal } from "@xterm/xterm";
import { useSyncExternalStore } from "react";
import { api, type Chunk, type Item } from "./api";

/** One open terminal. It lives outside React, so switching views keeps it. */
export interface Session {
  id: string;
  profile: string; // the ID of the profile it was opened in
  item: Item;
  term: Terminal;
  fit: FitAddon;
  ended: string; // why it ended, or empty while it runs
}

let sessions: Session[] = [];
const early = new Map<string, Chunk[]>(); // output that came before addSession
const watchers = new Set<() => void>();

function publish(next: Session[]) {
  sessions = next;
  watchers.forEach((w) => w());
}

export function useSessions(): Session[] {
  return useSyncExternalStore(
    (w) => (watchers.add(w), () => watchers.delete(w)),
    () => sessions,
  );
}

const theme = {
  background: "#12151c", foreground: "#d5dae3", cursor: "#d5dae3", cursorAccent: "#12151c",
  selectionBackground: "#33415c",
  black: "#1f242e", red: "#f08a80", green: "#7fc8a2", yellow: "#e3b866", blue: "#8fb6f5",
  magenta: "#cba4e3", cyan: "#7cc6cf", white: "#d5dae3",
  brightBlack: "#7a8393", brightRed: "#f7aaa2", brightGreen: "#a3dbbd", brightYellow: "#efcf90",
  brightBlue: "#b3cdf9", brightMagenta: "#dcc0ee", brightCyan: "#a2dae0", brightWhite: "#f5f7fa",
};

export function addSession(id: string, profile: string, item: Item): Session {
  const term = new Terminal({
    fontFamily: '"Geist Mono", ui-monospace, monospace',
    fontSize: 13.5, lineHeight: 1.25, scrollback: 10000, cursorBlink: true, theme,
  });
  const fit = new FitAddon();
  term.loadAddon(fit);
  const s: Session = { id, profile, item, term, fit, ended: "" };

  const send = sender(id);
  term.onData((d) => send(new TextEncoder().encode(d)));
  term.onBinary((d) => send(Uint8Array.from(d, (c) => c.charCodeAt(0))));
  term.onResize(({ cols, rows }) => void api.resize(id, cols, rows).catch(() => {}));
  term.attachCustomKeyEventHandler((e) => {
    // Ctrl+C belongs to the server, so copy is Ctrl+Shift+C (or Cmd+C on a Mac).
    if (e.type === "keydown" && e.ctrlKey && e.shiftKey && e.code === "KeyC") {
      e.preventDefault();
      if (term.hasSelection()) document.execCommand("copy");
      return false;
    }
    return !(e.ctrlKey && e.shiftKey && e.code === "KeyV"); // the browser pastes
  });

  publish([...sessions, s]);
  early.get(id)?.forEach(deliver);
  early.delete(id);
  return s;
}

/** Sends keystrokes one call at a time, so that they arrive in order. */
function sender(id: string) {
  let waiting: Uint8Array[] = [];
  let busy = false;
  return async (data: Uint8Array) => {
    waiting.push(data);
    if (busy) return;
    busy = true;
    try {
      while (waiting.length) {
        const all = waiting;
        waiting = [];
        await api.send(id, base64(all));
      }
    } catch {
      waiting = []; // the session ended, and its last chunk says so
    } finally {
      busy = false;
    }
  };
}

function base64(parts: Uint8Array[]): string {
  let s = "";
  for (const p of parts) for (let i = 0; i < p.length; i += 8192) s += String.fromCharCode(...p.subarray(i, i + 8192));
  return btoa(s);
}

function deliver(c: Chunk) {
  const s = sessions.find((x) => x.id === c.session);
  if (!s) {
    early.set(c.session, [...(early.get(c.session) ?? []), c]);
    return;
  }
  if (c.data) s.term.write(Uint8Array.from(atob(c.data), (x) => x.charCodeAt(0)));
  if (c.closed) {
    s.term.options.cursorBlink = false;
    s.term.write("\x1b[?25l");
    publish(sessions.map((x) => (x === s ? { ...s, ended: c.reason } : x)));
  }
}

export function removeSession(id: string) {
  const s = sessions.find((x) => x.id === id);
  if (!s) return;
  if (!s.ended) void api.closeSession(id).catch(() => {});
  s.term.dispose();
  publish(sessions.filter((x) => x.id !== id));
}

/** Removes the terminals that do not belong to this profile. */
export function keepSessions(profile: string) {
  sessions.filter((s) => s.profile !== profile).forEach((s) => removeSession(s.id));
}

export async function pump() {
  for (;;) {
    try {
      (await api.poll()).forEach(deliver);
    } catch {
      await new Promise((r) => setTimeout(r, 1000));
    }
  }
}
