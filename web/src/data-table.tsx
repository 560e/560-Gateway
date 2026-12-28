import type { CSSProperties, ReactNode } from "react";
import type { LucideIcon } from "lucide-react";

// Share the column names between the table header and the narrow-screen labels.
// The rows keep their controls, keys and focus when the viewport changes.
export function DataTable({
  headers,
  children,
  icons = {},
}: {
  headers: string;
  children: ReactNode;
  icons?: Record<string, LucideIcon>;
}) {
  const labels = headers.split("|");
  const style = Object.fromEntries(
    labels.map((name, i) => ["--column-" + (i + 1), JSON.stringify(name)]),
  ) as CSSProperties;
  return (
    <table className="data-table" style={style} role="table">
      <thead role="rowgroup">
        <tr role="row">
          {labels.map((name) => {
            const Icon = icons[name];
            return (
              <th key={name} scope="col">
                {Icon && <Icon aria-hidden="true" />}
                {name}
              </th>
            );
          })}
        </tr>
      </thead>
      <tbody role="rowgroup">{children}</tbody>
    </table>
  );
}
