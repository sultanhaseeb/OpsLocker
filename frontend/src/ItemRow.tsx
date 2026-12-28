import { Braces, Copy, Globe, Pencil, Server } from "lucide-react";
import { address, type Item, type Kind } from "./api";
import { EnvChip, useEnv } from "./envs";
import { Expires } from "./expiry";

const kinds: Record<Kind, [typeof Server, string]> = {
  server: [Server, "Server"], login: [Globe, "Login"], variable: [Braces, "Variable"],
};

export function ItemRow({ item, first, busy, live, onGo, onCopy, onEdit }: {
  item: Item; first: boolean; busy: boolean; live: boolean; onGo: () => void; onCopy: () => void; onEdit: () => void;
}) {
  const env = useEnv(item.env);
  const server = item.kind === "server";
  const keeps = item.kind === "variable"; // nothing to open, so copying is the main thing
  const verb = keeps ? "Copy value" : !server ? "Open" : live ? "Show" : busy ? "Connecting…" : "Connect";
  const [Icon, label] = kinds[item.kind] ?? [Braces, "Item"]; // a newer version may have made it
  const cell = `h-14 border-line px-2 first:pl-4 last:pr-4 [tr:not(:last-child)>&]:border-b ${first ? "bg-hover" : "group-hover:bg-hover"}`;
  return (
    <tr className="group">
      <th scope="row" className={`${cell} text-left font-medium`}>
        <span className="flex items-center gap-3">
          <Icon size={17} strokeWidth={1.6} className="shrink-0 text-soft" aria-label={label} />
          <span className="min-w-0">
            <span className="block truncate" title={item.name}>{item.name}</span>
            {item.tags.length > 0 && <span className="block truncate text-[13px] font-normal leading-[18px] text-soft" title={item.tags.join(", ")}>{item.tags.join(", ")}</span>}
            <Expires item={item} className="min-[961px]:hidden" />
          </span>
        </span>
      </th>
      <td className={`${cell} max-[960px]:hidden`}>
        <span className="selectable block truncate font-mono text-[13px] text-mid">
          {keeps ? <span aria-label="Hidden value" className="text-soft">••••••••</span> : server ? address(item) : item.url.replace(/^https?:\/\//, "").replace(/\/$/, "")}
        </span>
        <Expires item={item} />
      </td>
      <td className={cell}><EnvChip id={item.env} /></td>
      <td className={cell}>
        <span className="flex items-center justify-end gap-1">
          {live && (
            <span className="mr-2 inline-flex items-center gap-[7px] text-live">
              <span aria-hidden="true" className="size-2 rounded-full bg-live-dot" /><span className="max-[960px]:sr-only">Connected</span>
            </span>
          )}
          {first && !live && <span className="mr-2 text-soft max-[960px]:hidden">Press Enter</span>}
          {item.hasPassword && !keeps && !live && !first && (
            <button type="button" className="btn btn-quiet max-[960px]:!px-[9px]" title="Copy password" aria-label={`Copy password for ${[item.name, ...item.tags].join(", ")}`} onClick={onCopy}>
              <span className="max-[960px]:hidden">Copy password</span><Copy size={15} strokeWidth={1.7} className="min-[961px]:hidden" />
            </button>
          )}
          <button type="button" aria-label={`Edit ${[item.name, ...item.tags].join(", ")}`} title="Edit" onClick={onEdit} className="btn btn-quiet !px-[9px]"><Pencil size={15} strokeWidth={1.7} /></button>
          <button type="button" className="btn ml-1" disabled={busy} onClick={onGo} aria-label={`${verb} ${item.name}${[env?.name, ...item.tags].filter(Boolean).map((x) => `, ${x}`).join("")}`}>{verb}</button>
        </span>
      </td>
    </tr>
  );
}
