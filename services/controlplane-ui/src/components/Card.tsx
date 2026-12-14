import type React from "react";
import type { ReactNode } from "react";

export function Card(props: {
  title: string;
  subtitle: string;
  children: ReactNode;
  className?: string;
  headingLevel?: 2 | 3;
}): React.JSX.Element {
  const Title = props.headingLevel === 2 ? "h2" : "h3";
  return (
    <section className={`workspace-card rounded-3xl border border-slate-200/90 bg-white/95 p-5 shadow-xl shadow-slate-900/[0.07] ${props.className || ""}`}>
      <div className="workspace-card__header mb-5">
        <Title className="workspace-card__title m-0 text-base font-bold text-slate-950">{props.title}</Title>
        <p className="workspace-card__subtitle mt-1 text-sm leading-6 text-slate-500">{props.subtitle}</p>
      </div>
      <div>{props.children}</div>
    </section>
  );
}
