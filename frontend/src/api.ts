import { Call, Events } from "@wailsio/runtime";

export type Kind = "server" | "login" | "variable";
export type Color = "red" | "amber" | "green" | "blue" | "purple" | "grey";

/** ask: confirm before connecting, when Prefs.confirm is on. */
export interface Env { id: string; name: string; color: Color; ask: boolean }

export interface Profile { id: string; name: string }

export interface Prefs { autoLockMinutes: number; clipboardSeconds: number; confirm: "" | "on" | "off" }

/** A place in the window, in points from its top left. */
export interface Spot { x: number; y: number }

/** A bucket and how the AWS CLI reaches it. */
export interface S3Target { bucket: string; profile: string; region: string }

export interface S3Copy { key: string; version: string; name: string; at: string; size: number }

export interface TouchID { available: boolean; enabled: boolean }

export interface AppState {
  profiles: Profile[];
  profile: string; // the ID of the chosen one, or empty without any
  unlocked: boolean;
  platform: string;
  version: string;
  path: string;
  recovery: boolean; // whether the chosen profile has a recovery key, also while locked
  prefs: Prefs;
  envs: Env[];
  s3: (S3Target & { savedAt?: string }) | null; // null while locked, or without an S3 backup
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
  expires?: string; // a time in UTC; only a variable has one
  warnDays: number; // from the first reminder to expires
  ringing: boolean;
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
  expires: string | null;
  warnDays: number;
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

/** What the user is asked to confirm. The app knows it as "what"; see confirm.go. */
export interface Question { what: string; title: string; detail: string }

let asker: ((q: Question) => Promise<boolean>) | null = null;
export const setAsker = (fn: typeof asker) => { asker = fn; };

class Cancelled extends Error {}

/** Makes a call, and once more after the user has confirmed it, if the app wants that. */
async function guarded<T>(q: Question, fn: () => Promise<T>): Promise<T> {
  try {
    return await fn();
  } catch (e) {
    if (message(e) !== "Confirm that it is you." || !asker) throw e;
  }
  if (!(await asker(q))) throw new Cancelled();
  return fn();
}

const lessSafe: Question = { what: "settings", title: "Change this setting?", detail: "OpsLocker will ask you less often before it uses a password or key." };

type Named = Pick<Item, "id" | "name" | "kind">;

/** What an item keeps secret. */
export const secretOf = (i: { kind: Kind }) => (i.kind === "variable" ? "value" : "password");

export const api = {
  state: () => call<AppState>("State"),
  createProfile: (name: string, password: string) => call<void>("CreateProfile", name, password),
  chooseProfile: (id: string) => call<void>("ChooseProfile", id),
  renameProfile: (name: string) => call<void>("RenameProfile", name),
  deleteProfile: (password: string) => call<void>("DeleteProfile", password),
  saveEnv: (env: Env) => guarded(lessSafe, () => call<Env>("SaveEnv", env)),
  deleteEnv: (id: string) => guarded(lessSafe, () => call<void>("DeleteEnv", id)),
  unlock: (password: string) => call<void>("Unlock", password),
  touchID: () => call<TouchID>("TouchID"),
  unlockTouchID: (at: Spot) => call<boolean>("UnlockTouchID", at),
  moveTouchID: (to: Spot) => call<void>("MoveTouchID", to),
  cancelTouchID: () => call<void>("CancelTouchID"),
  setTouchID: (on: boolean) => call<boolean>("SetTouchID", on),
  confirmTouchID: (what: string, at: Spot) => call<boolean>("ConfirmTouchID", what, at),
  confirmPassword: (what: string, password: string) => call<void>("ConfirmPassword", what, password),
  lock: () => call<void>("Lock"),
  touch: () => call<void>("Touch"),
  list: () => call<Item[]>("List"),
  save: (input: ItemInput) => guarded(
    { what: `change:${input.id}`, title: `Change ${input.name}?`, detail: "This changes where its saved password or key can be used." },
    () => call<Item>("Save", input)),
  remove: (id: string) => call<void>("Delete", id),
  openURL: (id: string) => call<void>("OpenURL", id),
  reveal: (i: Named) => guarded(
    { what: `show:${i.id}`, title: `Show this ${secretOf(i)}?`, detail: `The ${secretOf(i)} of ${i.name} will be visible on your screen.` },
    () => call<string>("Reveal", i.id)),
  copyPassword: (i: Named) => guarded(
    { what: `copy:${i.id}`, title: `Copy this ${secretOf(i)}?`, detail: `Other apps can read the ${secretOf(i)} of ${i.name} until the clipboard clears.` },
    () => call<void>("CopyPassword", i.id)),
  copyUsername: (id: string) => call<void>("CopyUsername", id),
  pickKey: () => call<PickedKey | null>("PickKey"),
  connect: (i: Item, accept: string, cols: number, rows: number) => guarded(
    { what: `connect:${i.id}`, title: `Connect to ${i.name}?`, detail: address(i) },
    () => call<ConnectResult>("Connect", i.id, accept, cols, rows)),
  forgetHost: (id: string) => call<void>("ForgetHost", id),
  poll: () => call<Chunk[]>("Poll"),
  send: (session: string, base64: string) => call<void>("Send", session, base64),
  resize: (session: string, cols: number, rows: number) => call<void>("Resize", session, cols, rows),
  closeSession: (session: string) => call<void>("CloseSession", session),
  changePassword: (current: string, next: string) => call<void>("ChangePassword", current, next),
  /** Makes a key to show. It counts only after saveRecovery. */
  newRecovery: () => call<string>("NewRecovery"),
  copyRecovery: () => call<void>("CopyRecovery"),
  saveRecovery: (password: string) => call<void>("SaveRecovery", password),
  recover: (code: string, next: string) => call<void>("Recover", code, next),
  setPrefs: (p: Prefs) => call<void>("SetPrefs", p),
  exportBackup: () => call<string>("ExportBackup"),
  /** With a name, the backup becomes a new profile. */
  restoreBackup: (name: string) => call<boolean>("RestoreBackup", name),
  s3Profiles: () => call<string[]>("S3Profiles"),
  s3SignIn: (profile: string) => call<void>("S3SignIn", profile),
  setS3: (t: S3Target) => call<void>("SetS3", t),
  stopS3: () => call<void>("StopS3"),
  backupS3: () => call<void>("BackupS3"),
  s3Copies: (t: S3Target) => call<S3Copy[]>("S3Copies", t),
  /** With a name, the copy becomes a new profile. */
  restoreS3: (t: S3Target, c: S3Copy, name: string) => call<void>("RestoreS3", t, c.key, c.version, name),
  tasks: () => call<Task[]>("Tasks"),
  saveTask: (t: TaskInput) => call<void>("SaveTask", t),
  finishTask: (id: string, done: boolean) => call<void>("FinishTask", id, done),
  snoozeTask: (id: string, minutes: number) => call<void>("SnoozeTask", id, minutes),
  hideTask: (id: string) => call<void>("HideTask", id),
  deleteTask: (id: string) => call<void>("DeleteTask", id),
  hideExpiry: (id: string) => call<void>("HideExpiry", id),
  notifications: () => call<boolean>("Notifications"),
  askNotifications: () => call<boolean>("AskNotifications"),
  onTasks: (fn: () => void) => Events.On("tasks", fn),
  onLocked: (fn: () => void) => Events.On("locked", fn),
};

/** Empty when the user chose to cancel. */
export const message = (e: unknown) => (e instanceof Cancelled ? "" : e instanceof Error ? e.message : String(e));

export const address = (i: Pick<Item, "username" | "host" | "port">) =>
  `${i.username}@${i.host}${i.port === 22 ? "" : `:${i.port}`}`;
