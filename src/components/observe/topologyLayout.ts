// The phone shares the desktop nodes, edges and readings. Independently space
// each tier so a folded branch doesn't reserve columns for invisible children.
interface Point { x: number; y: number }
interface Node extends Point { id: string; kind: string; collapsibleKey?: string }
interface Edge { from: string; to: string; x1: number; y1: number; x2: number; y2: number }

export function phoneTree(nodes: Node[], edges: Edge[], vertical: boolean) {
  const index = new Map(nodes.map(n => [n.id, n]));
  const groups = nodes.filter(n => n.kind === "ssid" && n.collapsibleKey !== "router-wired");
  const switchNodes = nodes.filter(n => n.kind === "switch");
  const clients = nodes.filter(n => !n.collapsibleKey && n.kind !== "isp" && n.kind !== "switch");
  const isApBranch = (n: Node) => n.kind === "ap" || n.kind === "mesh" || n.kind.startsWith("ap-");
  const branches = nodes.filter(n => isApBranch(n) || n.collapsibleKey === "router-wired");
  let canvasW: number;
  let canvasH: number;
  if (vertical) {
    const spread = (slot: Node[]) => {
      slot.sort((a,b) => a.x - b.x);
      slot.forEach((n,i) => { n.x = (i + 0.5) * canvasW / slot.length; });
    };
    canvasW = Math.max(352, branches.length * 120, groups.length * 118);
    if (clients.length) {
      // The expanded desktop tree has already allocated a contiguous range
      // per parent. Preserve that ordering including empty sibling groups.
      let end = 0;
      for (const n of nodes) {
        n.x *= 0.88;
        end = Math.max(end, n.x);
      }
      canvasW = Math.max(canvasW, end + 86);
    } else {
      spread([index.get("isp")!]);
      spread([index.get("gateway")!]);
      spread(switchNodes);
      spread(branches);
      spread(groups);
    }
    for (const n of nodes) {
      n.y = n.id === "isp" ? 30
        : n.id === "gateway" ? 118
        : n.kind === "switch" ? 208
        : branches.includes(n) ? 300
        : groups.includes(n) ? 420
        : 556;
    }
    canvasH = clients.length ? 622 : groups.length ? 486 : branches.length ? 380 : 250;
  } else {
    const leafX = 536;
    const x = new Map([["isp", 26], ["gateway", 112], ["switch", 196]]);
    let maxY = 0;
    for (const n of nodes) {
      n.x = x.get(n.id) ?? (isApBranch(n) ? 286 : n.kind === "ssid" ? 404 : leafX);
      if (!clients.length) n.y = 42 + (n.y - 50) * 0.76;
      maxY = Math.max(maxY, n.y);
    }
    canvasW = clients.length ? leafX + 74 : groups.length || branches.length >= 3 ? 470 : branches.length ? 340 : 196;
    canvasH = maxY + 48;
  }
  for (const e of edges) {
    const from = index.get(e.from)!, to = index.get(e.to)!;
    if (vertical) {
      e.x1 = from.x;
      e.x2 = to.x;
      e.y1 = from.y + (from.kind === "isp" ? 30 : from.kind === "ssid" ? 44 : from.kind === "switch" ? 34 : 68);
      e.y2 = to.y - (to.kind === "ssid" ? 28 : 44);
    } else {
      e.x1 = from.x + (from.kind === "gateway" ? 44 : from.kind === "switch" ? 40 : from.kind === "ssid" ? 52 : 24);
      e.x2 = to.x - (to.kind === "gateway" ? 44 : to.kind === "switch" ? 40 : to.kind === "ssid" ? 52 : 22);
      e.y1 = from.y - 18;
      e.y2 = to.y - 18;
    }
  }
  return { canvasW, canvasH };
}

export function fitTree(width: number, height: number, treeWidth: number, treeHeight: number, manual = false) {
  const fit = Math.min(1, (width - 24) / treeWidth, (height - 24) / treeHeight);
  const minZoom = treeWidth <= 600 && treeHeight <= 660 ? 0.52 : 0.75;
  return Math.max(manual ? 0.02 : minZoom, Math.floor(fit * 100) / 100);
}
