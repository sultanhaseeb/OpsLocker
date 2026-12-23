import { useEffect, useRef } from "react";
import { address } from "./api";
import type { Session } from "./sessions";
import { EnvChip, useEnv } from "./envs";

export function TerminalView({ session: s, visible, mac, onClose, onReconnect, onAnother }: {
  session: Session; visible: boolean; mac: boolean; onClose: () => void; onReconnect: () => void; onAnother: () => void;
}) {
  const env = useEnv(s.item.env);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let gone = false;
    // The terminal measures its font once, so the font has to be there first.
    void document.fonts.load('13.5px "Geist Mono"').finally(() => {
      if (gone || !box.current) return;
      s.term.open(box.current);
      s.fit.fit();
      s.term.focus();
    });
    return () => { gone = true; };
  }, [s.term, s.fit]);

  useEffect(() => {
    if (!visible) return;
    const fit = () => { if (s.term.element) s.fit.fit(); };
    const o = new ResizeObserver(fit);
    o.observe(box.current!);
    if (!s.ended) s.term.focus();
    return () => o.disconnect();
  }, [visible, s.term, s.fit, s.ended]);

  return (
    <section className={`absolute inset-0 flex flex-col bg-screen ${visible ? "" : "invisible"}`} aria-hidden={!visible} aria-label={`Terminal for ${s.item.name}`}>
      <header className={`${mac ? "drag" : ""} flex shrink-0 items-center gap-3 border-b-2 bg-surface px-5 py-3 ${env?.color === "red" ? "border-[#c93a2e]" : "border-line"}`}>
        <h2 className="truncate text-[16px] font-semibold leading-6">{s.item.name}</h2>
        <EnvChip id={s.item.env} />
        {s.item.tags.length > 0 && <span className="max-w-[30%] shrink-0 truncate text-soft" title={s.item.tags.join(", ")}>{s.item.tags.join(", ")}</span>}
        <span className="selectable min-w-0 flex-1 truncate font-mono text-[13px] text-mid">{address(s.item)}</span>
        {!s.ended && <button className="btn btn-quiet" onClick={onAnother}>New terminal</button>}
        <button className="btn" onClick={onClose}>{s.ended ? "Close" : "Disconnect"}</button>
      </header>
      <div className="min-h-0 flex-1 py-4 pl-5 pr-1"><div ref={box} className="h-full" /></div>
      {s.ended && (
        <div role="status" className="flex shrink-0 items-center gap-3 border-t border-white/15 px-5 py-2 text-[#d5dae3]">
          <span className="flex-1">{s.ended}</span>
          <button className="rounded-[6px] bg-[#d5dae3] px-3 py-[6px] font-medium text-screen" onClick={onReconnect}>Reconnect</button>
        </div>
      )}
    </section>
  );
}
