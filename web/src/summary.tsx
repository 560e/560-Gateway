import { Activity, Network, Cable, ShieldCheck } from "lucide-react";
const symbols = [Activity, Network, Cable, ShieldCheck];
import type { ReactNode } from "react";
export function Summary({
  rows,
  icons = symbols,
  name = "",
}: {
  rows: [string, ReactNode, ReactNode?][];
  name?: string;
  icons?: typeof symbols;
}) {
  return (
    <dl className={"summary-grid " + name}>
      {rows.map(([key, value, note], i) => {
        const Icon = icons[i % icons.length];
        return (
          <div key={key}>
            <dt>
              <Icon size={17} />
              {key}
            </dt>
            <dd>{value ?? "—"}</dd>
            {note && <dd className="detail">{note}</dd>}
          </div>
        );
      })}
    </dl>
  );
}
