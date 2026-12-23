import { useEffect, useRef, useState } from "react";
import { Icon } from "../components/Icon";
import { ResourceLink } from "../platform/ResourceLink";
import "./dashboard.css";

export type DashboardPromotion = {
  id: string;
  title: string;
  href: string;
  image?: string;
  sponsored?: boolean;
};

export function DashboardPromotions({ promotions, intervalMs = 7000 }: {
  promotions: readonly DashboardPromotion[]; intervalMs?: number;
}) {
  if (!promotions.length) return null;
  return <PromotionSlot key={JSON.stringify(promotions.map(promotion => promotion.id))}
    promotions={promotions} intervalMs={intervalMs} />;
}

function PromotionSlot({ promotions, intervalMs }: {
  promotions: readonly DashboardPromotion[]; intervalMs: number;
}) {
  const multiple = promotions.length > 1;
  const track = useRef<HTMLDivElement>(null);
  const slot = useRef<HTMLElement>(null);
  const [active, setActive] = useState(0);
  const [motionReduced, setMotionReduced] = useState(() => window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false);
  const [playing, setPlaying] = useState(!motionReduced);
  const [visible, setVisible] = useState(false);
  const [pageVisible, setPageVisible] = useState(!document.hidden);
  const [hovered, setHovered] = useState(false);

  useEffect(() => {
    if (!multiple) return;
    const preference = window.matchMedia?.("(prefers-reduced-motion: reduce)");
    function onPreference(event: MediaQueryListEvent) {
      setMotionReduced(event.matches);
      if (event.matches) setPlaying(false);
    }
    function onVisibility() { setPageVisible(!document.hidden); }
    preference?.addEventListener("change", onPreference);
    document.addEventListener("visibilitychange", onVisibility);
    const observer = typeof IntersectionObserver === "undefined" ? undefined : new IntersectionObserver(([entry]) =>
      setVisible(entry.isIntersecting));
    if (observer && slot.current) observer.observe(slot.current);
    return () => {
      observer?.disconnect();
      preference?.removeEventListener("change", onPreference);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [multiple]);

  useEffect(() => {
    if (!multiple || !playing || !visible || !pageVisible || hovered) return;
    const timer = window.setTimeout(() => {
      const element = track.current;
      element?.scrollTo({
        left: ((active + 1) % promotions.length) * element.clientWidth,
        behavior: motionReduced ? "auto" : "smooth"
      });
    }, intervalMs);
    return () => window.clearTimeout(timer);
  }, [active, hovered, intervalMs, motionReduced, multiple, pageVisible, playing, promotions.length, visible]);

  function choose(index: number) {
    setPlaying(false);
    const element = track.current;
    element?.scrollTo({ left: index * element.clientWidth, behavior: motionReduced ? "auto" : "smooth" });
  }

  return <section className="dashboard-promotion" aria-label="Promotions" aria-roledescription={multiple ? "carousel" : undefined}
    ref={slot}
    onFocus={event => { if (multiple && event.target.matches(":focus-visible")) setPlaying(false); }}
    onPointerEnter={event => { if (multiple && event.pointerType !== "touch") setHovered(true); }}
    onPointerLeave={() => setHovered(false)}>
    {multiple && <div className="dashboard-promotion__controls">
      <button type="button" className="workspace-icon-control" aria-label={playing ? "Pause ad rotation" : "Resume ad rotation"}
        onClick={() => setPlaying(value => !value)}><Icon name={playing ? "pause" : "play"} /></button>
      <div className="dashboard-promotion__dots" role="group" aria-label="Choose a promotion">
        {promotions.map((promotion, index) =>
          <button type="button" className="workspace-icon-control dashboard-promotion__dot" key={promotion.id}
            aria-label={`Show ${promotion.title}`} aria-current={active === index ? "true" : undefined}
            onClick={() => choose(index)} />)}
      </div>
    </div>}
    <div className="dashboard-promotion__track" ref={track}
      onScroll={event => {
        const element = event.currentTarget;
        if (element.clientWidth > 0) {
          setActive(Math.max(0, Math.min(promotions.length - 1, Math.round(element.scrollLeft / element.clientWidth))));
        }
      }}
      onPointerDown={event => { if (multiple && event.pointerType !== "mouse") setPlaying(false); }}
      onWheel={event => { if (multiple && Math.abs(event.deltaX) > Math.abs(event.deltaY)) setPlaying(false); }}>
      {promotions.map((promotion, index) =>
        <div className="dashboard-promotion__slide" key={promotion.id}
          ref={element => { if (element) element.inert = index !== active; }}
          role={multiple ? "group" : undefined} aria-roledescription={multiple ? "slide" : undefined}
          aria-label={multiple ? promotion.title : undefined}>
          <ResourceLink className="dashboard-promotion__link" href={promotion.href}>
            <span className="dashboard-promotion__copy">
              {promotion.sponsored && <span>Sponsored</span>}
              <strong>{promotion.title}</strong>
            </span>
            <span className="dashboard-promotion__art" aria-hidden="true">
              {promotion.image ? <img src={promotion.image} alt="" /> : <Icon name="service-grid" />}
            </span>
            <Icon name="chevron-right" />
          </ResourceLink>
        </div>)}
    </div>
  </section>;
}
