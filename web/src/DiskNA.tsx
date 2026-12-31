// "Disk usage not applicable" (decision 0177): a VM or container whose disk usage Rackward should not record.
// On its own page a switch, next to "Fine when it's off".
import { useState } from "react";
import { api, HttpError, type DeviceDTO } from "./api";
import { Toggle } from "./HomeDrawer";
import { forAdmins } from "./role";

const why = "No disk-usage health item for this guest. For a VM that can't run the QEMU guest agent, such as DOS.";

export const DiskNASwitch = forAdmins(Switch);
function Switch({ d, onChanged }: { d: DeviceDTO; onChanged: () => void }) {
  const [err, setErr] = useState("");
  if (!d.guest_kind) return null;
  return (
    <div className="fine-off">
      <Toggle
        checked={!!d.disk_na}
        onChange={(v) => {
          setErr("");
          api
            .diskNA([d.id], v)
            .then(onChanged)
            .catch((e) => setErr(e instanceof HttpError ? e.message : "Could not save it."));
        }}
      >
        Disk usage not applicable
      </Toggle>
      <p className="muted small">{why}</p>
      {err && <p className="error small">{err}</p>}
    </div>
  );
}
