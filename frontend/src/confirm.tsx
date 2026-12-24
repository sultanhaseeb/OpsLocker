import { Fingerprint } from "lucide-react";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { flushSync } from "react-dom";
import { api, message, setAsker, type Question } from "./api";
import { Dialog, Field, Footer, Problem } from "./ui";

/** Shows the question when a guarded call needs one. The app itself decides when. */
export function Confirm() {
  const [asked, setAsked] = useState<{ q: Question; answer: (yes: boolean) => void } | null>(null);
  const current = useRef(asked);
  current.current = asked;
  useEffect(() => {
    const end = () => { current.current?.answer(false); setAsked(null); };
    setAsker((q) => new Promise((answer) => { end(); setAsked({ q, answer }); }));
    const off = api.onLocked(end);
    return () => { off(); end(); setAsker(null); };
  }, []);
  if (!asked) return null;
  const done = (yes: boolean) => { asked.answer(yes); setAsked(null); };
  return <Box key={asked.q.what} q={asked.q} done={done} />;
}

function Box({ q, done }: { q: Question; done: (yes: boolean) => void }) {
  const [touch, setTouch] = useState(false);
  const [waiting, setWaiting] = useState(false); // for a finger
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const sign = useRef<HTMLDivElement>(null);
  const listening = useRef(false);
  const gone = useRef(false);
  const failures = useRef(0);
  const again = useRef<number>(undefined);

  const spot = () => {
    const r = sign.current!.getBoundingClientRect();
    return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
  };

  // macOS draws its fingerprint sign over the element "sign", as on the lock screen.
  async function listen() {
    if (listening.current || gone.current) return;
    listening.current = true;
    try {
      const now = await api.touchID();
      if (gone.current) return;
      const on = now.available && now.enabled;
      flushSync(() => { setTouch(on); setWaiting(on); });
      if (!on) return;
      if (await api.confirmTouchID(q.what, spot())) {
        if (!gone.current) done(true);
        return;
      }
    } catch (e) {
      failures.current++;
      if (!gone.current) setProblem(message(e));
    } finally {
      listening.current = false;
      if (!gone.current) setWaiting(false);
    }
    if (!gone.current && failures.current < 3) again.current = window.setTimeout(() => void listen(), 1000);
  }

  useEffect(() => {
    gone.current = false;
    void listen();
    const placed = () => { if (listening.current && sign.current) void api.moveTouchID(spot()).catch(() => {}); };
    addEventListener("resize", placed);
    return () => {
      gone.current = true;
      clearTimeout(again.current);
      removeEventListener("resize", placed);
      if (listening.current) void api.cancelTouchID().catch(() => {});
    };
  }, []);

  // The box grows with a problem, which moves the sign.
  useEffect(() => { if (waiting && listening.current && sign.current) void api.moveTouchID(spot()).catch(() => {}); }, [waiting, problem]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setProblem("");
    try {
      await api.confirmPassword(q.what, password);
      if (!gone.current) done(true);
    } catch (err) {
      if (!gone.current) { setProblem(message(err)); setBusy(false); }
    }
  }

  return (
    <Dialog title={q.title} onClose={() => done(false)}>
      <form onSubmit={submit}>
        <div className="space-y-5 px-6 pb-6 pt-1">
          <p className="break-words text-soft">{q.detail}</p>
          {touch && (
            <div className="flex min-h-16 items-center gap-4">
              <div ref={sign} className="grid size-16 shrink-0 place-items-center text-soft">{!waiting && <Fingerprint size={36} />}</div>
              {waiting
                ? <p role="status" className="font-medium">Touch the sensor to confirm</p>
                : <button type="button" className="btn" onClick={() => { failures.current = 0; clearTimeout(again.current); setProblem(""); void listen(); }}>Try Touch ID again</button>}
            </div>
          )}
          <Field label={touch ? "Or use your master password" : "Master password"}>
            <input className="field" type="password" data-focus autoComplete="off" value={password} onChange={(e) => setPassword(e.target.value)} />
          </Field>
          <Problem>{problem}</Problem>
        </div>
        <Footer>
          <button type="button" className="btn !h-[38px]" onClick={() => done(false)}>Cancel</button>
          <button className="btn btn-main" disabled={busy || !password}>{busy ? "Checking…" : "Confirm"}</button>
        </Footer>
      </form>
    </Dialog>
  );
}
