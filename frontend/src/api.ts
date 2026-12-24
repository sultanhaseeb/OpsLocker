import { Call, Events } from "@wailsio/runtime";

export type Kind = "server" | "login";
export type Color = "red" | "amber" | "green" | "blue" | "purple" | "grey";

export interface Env { id: string; name: string; color: Color }

export interface Profile { id: string; name: string }

export interface Prefs { autoLockMinutes: number; clipboardSeconds: number }

/** A place in the window, in points from its top left. */
export interface Spot { x: number; y: number }

export interface TouchID { available: boolean; enabled: boolean }

export interface AppState {
  profiles: Profile[];
  profile: string; // the ID of the chosen one, or empty without any
  unlocked: boolean;
  platform: string;
  version: string;
  path: string;
  prefs: Prefs;
  envs: Env[];
  ringing: number; // reminders that wait, also while locked
}

export interface Task {
  id: string;
  title: string;
  note: string;
  due: string; // a time in UTC, as are the others
  before: number; // minutes from the first reminder to due
  every: number; // minutes between reminders, or 0 for no repeat
  snoozed?: string;
  doneAt?: string;
  ringing: boolean;
}

export type TaskInput = Pick<Task, "id" | "title" | "note" | "due" | "before" | "every">;

export interface Item {
  id: string;
  kind: Kind;
  name: string;
  project: string;
  env: string; // the ID of an Env, or empty
  tags: string[];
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
  env: string; // the ID of an Env, or empty
  tags: string[];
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
  createProfile: (name: string, password: string) => call<void>("CreateProfile", name, password),
  chooseProfile: (id: string) => call<void>("ChooseProfile", id),
  renameProfile: (name: string) => call<void>("RenameProfile", name),
  deleteProfile: (password: string) => call<void>("DeleteProfile", password),
  saveEnv: (env: Env) => call<Env>("SaveEnv", env),
  deleteEnv: (id: string) => call<void>("DeleteEnv", id),
  unlock: (password: string) => call<void>("Unlock", password),
  touchID: () => call<TouchID>("TouchID"),
  unlockTouchID: (at: Spot) => call<boolean>("UnlockTouchID", at),
  moveTouchID: (to: Spot) => call<void>("MoveTouchID", to),
  cancelTouchID: () => call<void>("CancelTouchID"),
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
  /** With a name, the backup becomes a new profile. */
  restoreBackup: (name: string) => call<boolean>("RestoreBackup", name),
  tasks: () => call<Task[]>("Tasks"),
  saveTask: (t: TaskInput) => call<void>("SaveTask", t),
  finishTask: (id: string, done: boolean) => call<void>("FinishTask", id, done),
  snoozeTask: (id: string, minutes: number) => call<void>("SnoozeTask", id, minutes),
  hideTask: (id: string) => call<void>("HideTask", id),
  deleteTask: (id: string) => call<void>("DeleteTask", id),
  notifications: () => call<boolean>("Notifications"),
  askNotifications: () => call<boolean>("AskNotifications"),
  onTasks: (fn: () => void) => Events.On("tasks", fn),
  onLocked: (fn: () => void) => Events.On("locked", fn),
};

export const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

export const address = (i: Pick<Item, "username" | "host" | "port">) =>
  `${i.username}@${i.host}${i.port === 22 ? "" : `:${i.port}`}`;
