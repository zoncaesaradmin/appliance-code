import React from "react";
import { ResourceLink } from "../platform/ResourceLink";

/** Presentation supplied by the offering owner; server order is preserved. */
export type OfferingProvider = {
  id: string;
  name: string;
  details?: readonly string[];
  availability: string;
  href?: string;
  onChoose?: () => void;
};

export function ProviderList(props: {
  providers: readonly OfferingProvider[];
  loading: boolean;
  error?: string;
  hasMore: boolean;
  onLoadMore: () => void;
  onRetry: () => void;
}) {
  return <section aria-label="Providers">
    <h2>Providers</h2>
    {props.providers.length > 0 && <ul className="provider-grid">{props.providers.map((provider) => <li className="workspace-resource" key={provider.id}>
      <h3>{provider.name}</h3>
      <p>{provider.availability}</p>
      {provider.details?.map((detail, index) => <p key={index}>{detail}</p>)}
      {provider.href && <ResourceLink className="button button--secondary" href={provider.href}>Choose {provider.name}</ResourceLink>}
      {!provider.href && provider.onChoose && <button className="button button--secondary" type="button" onClick={provider.onChoose}>Choose {provider.name}</button>}
    </li>)}</ul>}
    {props.loading && <p role="status">Loading providers…</p>}
    {props.error && <div role="alert"><p>Could not load providers. {props.error}</p><button className="button button--secondary" type="button" onClick={props.onRetry}>Retry providers</button></div>}
    {!props.loading && !props.error && !props.providers.length && <p>No providers are available here yet.</p>}
    {props.hasMore && !props.error && <button className="button button--secondary" type="button" disabled={props.loading} onClick={props.onLoadMore}>Show more providers</button>}
  </section>;
}
