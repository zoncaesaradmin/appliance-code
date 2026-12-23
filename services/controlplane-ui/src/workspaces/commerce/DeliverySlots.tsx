import { Icon } from "../../components/Icon";
import type { WaterAvailability } from "./api";
import { deliveryOrderBy, deliverySlotLabels } from "./waterDeliveryTime";
import "./delivery-slots.css";

export function DeliverySlots({ delivery, showLater = false }: { delivery?: WaterAvailability; showLater?: boolean }) {
  if (!delivery) return null;
  if (!delivery.windows.length) return <p className="workspace-muted">No delivery window is available yet.</p>;
  return <section className={showLater ? "workspace-resource delivery-slots-panel" : undefined}
    aria-label={showLater ? "Delivery slots" : "Delivery slot"}>
    {showLater && <h2 className="delivery-slots-heading"><Icon name="truck" />Delivery slots</h2>}
    <ol className="delivery-slots" role="list">
      {delivery.windows.slice(0, showLater ? 3 : 1).map((window, index) => {
        const { date, calendar, hours } = deliverySlotLabels(window);
        const next = index === 0;
        return <li key={window.start} className={next ? "delivery-slot delivery-slot--next" : "delivery-slot"}>
          <time className="delivery-slot-date" dateTime={window.start}>
            <span className="sr-only">{date}</span>
            <span className="delivery-slot-calendar" aria-hidden="true">
              <span>{calendar.weekday}</span><strong>{calendar.day}</strong><span>{calendar.month}</span>
            </span>
          </time>
          <div className="delivery-slot-details">
            {next && <span className="delivery-slot-next">Next delivery</span>}
            <strong className="delivery-slot-hours">{hours}</strong>
            {next && <span className="delivery-slot-cutoff"><Icon name="clock" />Order by {deliveryOrderBy(window)}</span>}
          </div>
        </li>;
      })}
    </ol>
  </section>;
}
