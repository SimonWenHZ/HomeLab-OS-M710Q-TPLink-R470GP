import { tr } from "../i18n/index.ts";

/**
 * What a wired uplink is called on the panel. Collectors and site.json spell it
 * "有线直连 (ETH)", "1G 有线", "Wired (ETH)" and so on; the console shows one word.
 */
export function wiredText(raw?: string): string | undefined {
  if (!raw) return undefined;
  return /有线|wired|eth/i.test(raw) ? tr("有线") : raw;
}
