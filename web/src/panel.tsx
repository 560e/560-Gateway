import type { ReactNode } from "react";
import type { LucideIcon } from "lucide-react";

type PanelProps = {
  title: string;
  icon?: LucideIcon;
  art?: "router" | "globe" | "uplink" | "silicon" | "cluster";
  action?: ReactNode;
  children: ReactNode;
};

export function Panel({
  title,
  icon: Icon,
  art,
  action,
  children,
}: PanelProps) {
  return (
    <section className="panel" data-art={art}>
      <h2>
        {Icon ? (
          <span className="panel-title">
            <Icon size={18} aria-hidden="true" />
            {title}
          </span>
        ) : (
          title
        )}
        {action}
      </h2>
      {children}
    </section>
  );
}
