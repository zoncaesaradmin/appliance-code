import { useEffect, useRef, useState } from "react";
import { Icon } from "../components/Icon";
import { ResourceLink } from "../platform/ResourceLink";
import "./dashboard.css";

export type DashboardAdvertisement = {
  id: string;
  title: string;
  href: string;
  image?: string;
  sponsored?: boolean;
};

export function DashboardAdvertisements({ advertisements, intervalMs = 7000 }: {
  advertisements: readonly DashboardAdvertisement[]; intervalMs?: number;
}) {
  if (!advertisements.length) return null;
  return <AdvertisementSlot key={JSON.stringify(advertisements.map(advertisement => advertisement.id))}
    advertisements={advertisements} intervalMs={intervalMs} />;
}

function AdvertisementSlot({ advertisements, intervalMs }: {
  advertisements: readonly DashboardAdvertisement[]; intervalMs: number;
}) {
  const multiple = advertisements.length > 1;
  const track = useRef<HTMLDivElement>(null);
  const slot = useRef<HTMLElement>(null);
  const dots = useRef<HTMLDivElement>(null);
  const [active, setActive] = useState(0);
  const [motionReduced, setMotionReduced] = useState(() => window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false);
  const [playing, setPlaying] = useState(!motionReduced);
  const [visible, setVisible] = useState(() => typeof IntersectionObserver === "undefined");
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
        left: ((active + 1) % advertisements.length) * element.clientWidth,
        behavior: motionReduced ? "auto" : "smooth"
      });
    }, intervalMs);
    return () => window.clearTimeout(timer);
  }, [active, hovered, intervalMs, motionReduced, multiple, pageVisible, playing, advertisements.length, visible]);

  useEffect(() => {
    const strip = dots.current;
    const dot = strip?.querySelector<HTMLButtonElement>('[aria-current="true"]');
    if (!strip || !dot || strip.scrollWidth <= strip.clientWidth) return;
    if (dot.offsetLeft < strip.scrollLeft || dot.offsetLeft + dot.offsetWidth > strip.scrollLeft + strip.clientWidth) {
      strip.scrollLeft = dot.offsetLeft + (dot.offsetWidth - strip.clientWidth) / 2;
    }
  }, [active]);

  function choose(index: number) {
    setPlaying(false);
    const element = track.current;
    element?.scrollTo({ left: index * element.clientWidth, behavior: motionReduced ? "auto" : "smooth" });
  }

  return <section className="dashboard-advertisement" aria-label="Advertisements" aria-roledescription={multiple ? "carousel" : undefined}
    ref={slot}
    onFocus={event => { if (multiple && event.target.matches(":focus-visible")) setPlaying(false); }}
    onPointerEnter={event => { if (multiple && event.pointerType !== "touch") setHovered(true); }}
    onPointerLeave={() => setHovered(false)}>
    {multiple && <div className="dashboard-advertisement__controls">
      <button type="button" className="workspace-icon-control" aria-label={playing ? "Pause ad rotation" : "Resume ad rotation"}
        onClick={() => setPlaying(value => !value)}><Icon name={playing ? "pause" : "play"} /></button>
      <div className="dashboard-advertisement__dots" role="group" aria-label="Choose an advertisement" ref={dots}>
        {advertisements.map((advertisement, index) =>
          <button type="button" className="workspace-icon-control dashboard-advertisement__dot" key={advertisement.id}
            aria-label={`Show ${advertisement.title}`} aria-current={active === index ? "true" : undefined}
            onClick={() => choose(index)} />)}
      </div>
    </div>}
    <div className="dashboard-advertisement__track" ref={track}
      onScroll={event => {
        const element = event.currentTarget;
        if (element.clientWidth > 0) {
          setActive(Math.max(0, Math.min(advertisements.length - 1, Math.round(element.scrollLeft / element.clientWidth))));
        }
      }}
      onPointerDown={event => { if (multiple && event.pointerType !== "mouse") setPlaying(false); }}
      onWheel={event => { if (multiple && Math.abs(event.deltaX) > Math.abs(event.deltaY)) setPlaying(false); }}>
      {advertisements.map((advertisement, index) =>
        <div className="dashboard-advertisement__slide" key={advertisement.id}
          ref={element => { if (element) element.inert = index !== active; }}
          role={multiple ? "group" : undefined} aria-roledescription={multiple ? "slide" : undefined}
          aria-label={multiple ? advertisement.title : undefined}>
          <ResourceLink className="dashboard-advertisement__link" href={advertisement.href}>
            <span className="dashboard-advertisement__copy">
              {advertisement.sponsored && <span>Sponsored</span>}
              <strong>{advertisement.title}</strong>
            </span>
            <span className="dashboard-advertisement__art" aria-hidden="true">
              <AdvertisementArt key={advertisement.image} image={advertisement.image} eager={index === active} />
            </span>
            <Icon name="chevron-right" />
          </ResourceLink>
        </div>)}
    </div>
  </section>;
}

function AdvertisementArt({ image, eager }: { image?: string; eager: boolean }) {
  const [failed, setFailed] = useState(false);
  return image && !failed
    ? <img src={image} alt="" loading={eager ? "eager" : "lazy"} onError={() => setFailed(true)} />
    : <Icon name="service-grid" />;
}
