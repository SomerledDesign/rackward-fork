// Wall jack outlets on the map: each numbered port is its own cable run.
import type { TopoLink, TopoNode } from "./api";

export interface JackOutlet {
  n: number;
  used: boolean;
  name?: string;
  far?: string;
}

/** The outlets of a map wall jack, or undefined for any other device. */
export function jackOutlets(d: Pick<TopoNode, "id" | "kind" | "ports">, links: TopoLink[], names?: Map<string, string>): JackOutlet[] | undefined {
  if (d.kind !== "jack" || d.ports < 1) return undefined;
  const n = Math.min(8, d.ports);
  return Array.from({ length: n }, (_, i) => {
    const port = `Port${i + 1}`;
    const l = links.find((x) => (x.a.device_id === d.id && x.a.interface === port) || (x.b.device_id === d.id && x.b.interface === port));
    if (!l) return { n: i + 1, used: false };
    const far = l.a.device_id === d.id ? l.b : l.a;
    const farName = names?.get(far.device_id);
    return {
      n: i + 1,
      used: true,
      name: l.name?.trim() || undefined,
      far: [farName, far.label || far.interface].filter(Boolean).join(" ") || undefined,
    };
  });
}
