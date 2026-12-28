import type { PointerEvent, ReactNode } from "react";
import type { LucideIcon } from "lucide-react";

function tiltCard(event: PointerEvent<HTMLLIElement>) {
  if (
    event.pointerType !== "mouse" ||
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
  )
    return;
  const card = event.currentTarget;
  const bounds = card.getBoundingClientRect();
  const x = (event.clientX - bounds.left) / bounds.width;
  const y = (event.clientY - bounds.top) / bounds.height;
  card.style.setProperty("--tilt-x", String(x));
  card.style.setProperty("--tilt-y", String(y));
}

export function InfoCard({
  children,
  active,
}: {
  children: ReactNode;
  active?: boolean;
}) {
  return (
    <li
      className="info-card"
      data-active={active}
      onPointerMove={tiltCard}
      onPointerLeave={({ currentTarget }) => {
        currentTarget.style.removeProperty("--tilt-x");
        currentTarget.style.removeProperty("--tilt-y");
      }}
    >
      {children}
    </li>
  );
}

export function Fact({
  title,
  icon: Icon,
  children,
}: {
  title: string;
  icon?: LucideIcon;
  children: ReactNode;
}) {
  return (
    <InfoCard>
      <small>
        {Icon && <Icon size={17} aria-hidden="true" />}
        {title}
      </small>
      <strong>{children ?? "—"}</strong>
    </InfoCard>
  );
}
