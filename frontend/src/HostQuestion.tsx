import type { ConnectResult, Item } from "./api";
import { Dialog, Footer } from "./ui";

const Print = ({ label, value }: { label: string; value: string }) => (
  <div>
    <dt className="mb-[6px] font-medium">{label}</dt>
    <dd className="selectable break-all rounded-[7px] border border-line bg-side px-3 py-2 font-mono text-[13px]">{value || "Not available"}</dd>
  </div>
);

export function HostQuestion({ item, q, onCancel, onTrust, onForget }: {
  item: Item; q: ConnectResult; onCancel: () => void; onTrust: () => void; onForget: () => void;
}) {
  if (q.question === "changed")
    return (
      <Dialog title={`${item.name} is not the server you saved`} onClose={onCancel}>
        <div className="space-y-4 px-6 pb-6 pt-2">
          <p>
            The identity at {q.address} has changed. This is normal if the server was rebuilt. If it was not, someone may be
            intercepting the connection. Your login was not sent.
          </p>
          <dl className="space-y-3">
            <Print label="Saved identity" value={q.savedFingerprint} />
            <Print label="Identity now" value={q.fingerprint} />
          </dl>
        </div>
        <Footer>
            <button className="btn !h-[38px] !text-danger" onClick={onForget}>It was rebuilt, forget the old one</button>
            <button className="btn btn-main" data-focus onClick={onCancel}>Don't connect</button>
        </Footer>
      </Dialog>
    );
  return (
    <Dialog title={`First connection to ${item.name}`} onClose={onCancel}>
      <div className="space-y-4 px-6 pb-6 pt-2">
        <p>
          Check that this fingerprint matches the one from your cloud console or your team. OpsLocker remembers it and warns you
          if it ever changes.
        </p>
        <dl><Print label={`Fingerprint of ${q.address} (${q.keyType})`} value={q.fingerprint} /></dl>
      </div>
      <Footer>
          <button className="btn !h-[38px]" onClick={onCancel}>Cancel</button>
          <button className="btn btn-main" onClick={onTrust}>Trust and connect</button>
      </Footer>
    </Dialog>
  );
}
