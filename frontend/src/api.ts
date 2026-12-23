import { Call, Events } from "@wailsio/runtime";

export type Kind = "server" | "login";
export type Env = "" | "dev" | "staging" | "prod";

export interface Prefs { autoLockMinutes: number; clipboardSeconds: number }

export interface TouchID { available: boolean; enabled: boolean }

export interface AppState {
  exists: boolean;
  unlocked: boolean;
  platform: string;
  version: string;
  path: string;
  prefs: Prefs;
}

export interface Item {
  id: string;
  kind: Kind;
  name: string;
  project: string;
  env: Env;
  url: string;
  host: string;
  port: number;
  username: string;
  hasPassword: boolean;
  hasKey: boolean;
  keyType: string;
  keyFingerprint: string;
}

/** A null secret stays as it was; an empty one is removed. */
export interface ItemInput {
  id: string;
  kind: Kind;
  name: string;
  project: string;
  env: Env;
  url: string;
  host: string;
  port: number;
  username: string;
  password: string | null;
  passphrase: string | null;
  keyToken: string;
  keyText: string;
  removeKey: boolean;
}

export interface PickedKey { token: string; path: string; type: string; fingerprint: string; encrypted: boolean }

export interface ConnectResult {
  session: string;
  question: "" | "unknown" | "changed";
  address: string;
  keyType: string;
  fingerprint: string;
  savedFingerprint: string;
}

export interface Chunk { session: string; data: string | null; closed: boolean; reason: string }

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  try {
    return (await Call.ByName(`main.API.${method}`, ...args)) as T;
  } catch (e) {
    throw new Error(readable(e));
  }
}

function readable(e: unknown): string {
  let s = e instanceof Error ? e.message : String(e);
  s = s.replace(/^.*Bound method returned an error:\s*/s, "").trim();
  return s ? s[0].toUpperCase() + s.slice(1) + (/[.!?]$/.test(s) ? "" : ".") : "Something went wrong.";
}

export const api = {
  state: () => call<AppState>("State"),
  create: (password: string) => call<void>("Create", password),
  unlock: (password: string) => call<void>("Unlock", password),
  touchID: () => call<TouchID>("TouchID"),
  unlockTouchID: () => call<boolean>("UnlockTouchID"),
  setTouchID: (on: boolean) => call<boolean>("SetTouchID", on),
  lock: () => call<void>("Lock"),
  touch: () => call<void>("Touch"),
  list: () => call<Item[]>("List"),
  save: (input: ItemInput) => call<Item>("Save", input),
  remove: (id: string) => call<void>("Delete", id),
  openURL: (id: string) => call<void>("OpenURL", id),
  reveal: (id: string) => call<string>("Reveal", id),
  copyPassword: (id: string) => call<void>("CopyPassword", id),
  copyUsername: (id: string) => call<void>("CopyUsername", id),
  pickKey: () => call<PickedKey | null>("PickKey"),
  connect: (id: string, accept: string, cols: number, rows: number) =>
    call<ConnectResult>("Connect", id, accept, cols, rows),
  forgetHost: (id: string) => call<void>("ForgetHost", id),
  poll: () => call<Chunk[]>("Poll"),
  send: (session: string, base64: string) => call<void>("Send", session, base64),
  resize: (session: string, cols: number, rows: number) => call<void>("Resize", session, cols, rows),
  closeSession: (session: string) => call<void>("CloseSession", session),
  changePassword: (current: string, next: string) => call<void>("ChangePassword", current, next),
  setPrefs: (p: Prefs) => call<void>("SetPrefs", p),
  exportBackup: () => call<string>("ExportBackup"),
  restoreBackup: () => call<boolean>("RestoreBackup"),
  onLocked: (fn: () => void) => Events.On("locked", fn),
};

export const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

export const envs: { value: Env; label: string }[] = [
  { value: "dev", label: "Dev" },
  { value: "staging", label: "Staging" },
  { value: "prod", label: "Prod" },
];

export const envLabel = (e: Env) => envs.find((x) => x.value === e)?.label ?? "";

export const address = (i: Pick<Item, "username" | "host" | "port">) =>
  `${i.username}@${i.host}${i.port === 22 ? "" : `:${i.port}`}`;
