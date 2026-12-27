import type { NetControllerInfo, NetworkSnapshot } from "../types/network.ts";

/** Short label for the gateway in topology views: host name first, then the model's first word. */
export function routerShortName(snap: NetworkSnapshot): string {
  const host = (snap.router.hostName || "").trim();
  if (host) return host;
  const model = (snap.router.model || "").trim();
  if (model) return model.split(/\s+/)[0];
  return "Router";
}

/** Formats the wired NIC array exactly as the kernel enumerates it. */
/** Intel PCI ids the agent reports raw as `0x____`; display names only. */
const PCI_CHIP_NAMES: Record<string, string> = {
  "0x153a": "I217-LM",
  "0x153b": "I217-V",
  "0x155a": "I218-LM",
  "0x15a0": "I218-LM",
  "0x15a1": "I218-V",
  "0x15b7": "I219-LM",
  "0x15b8": "I219-V",
  "0x15bb": "I219-LM",
  "0x157b": "I210",
  "0x1533": "I210",
};

export function netArrayText(cards: NetControllerInfo[] | undefined): string {
  if (!cards || cards.length === 0) return "—";
  return cards
    .map((c) => `${c.vendor} ${PCI_CHIP_NAMES[c.chip?.toLowerCase() ?? ""] ?? c.chip} × ${c.count}`)
    .join(" / ");
}
