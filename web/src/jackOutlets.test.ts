import { describe, expect, it } from "vitest";
import type { TopoLink } from "./api";
import { jackOutlets } from "./jackOutlets";

const link = (id: string, jackPort: string, sw: string, swPort: string, name?: string): TopoLink =>
  ({
    id,
    a: { device_id: "jack", interface: jackPort, label: jackPort },
    b: { device_id: sw, interface: swPort, label: swPort },
    source: "manual",
    confidence: 100,
    status: "up",
    first_seen: "",
    last_seen: "",
    name,
  }) as TopoLink;

describe("jackOutlets", () => {
  it("numbers every outlet and keeps each run apart", () => {
    const names = new Map([["sw", "sw-core-01"]]);
    const got = jackOutlets({ id: "jack", kind: "jack", ports: 4 }, [
      link("1", "Port1", "sw", "Port3", "desk left"),
      link("2", "Port2", "sw", "Port4"),
      link("3", "Port3", "sw", "Port5", "printer"),
    ], names);
    expect(got).toEqual([
      { n: 1, used: true, name: "desk left", far: "sw-core-01 Port3" },
      { n: 2, used: true, far: "sw-core-01 Port4" },
      { n: 3, used: true, name: "printer", far: "sw-core-01 Port5" },
      { n: 4, used: false },
    ]);
  });
  it("is only for wall jacks", () => {
    expect(jackOutlets({ id: "sw", kind: "switch", ports: 8 }, [])).toBeUndefined();
  });
});
