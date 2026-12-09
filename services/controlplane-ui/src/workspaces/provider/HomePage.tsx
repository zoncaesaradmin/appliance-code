import React from "react";
import { Card } from "../../components";
import { navigate } from "../../lib/navigate";
import { useProviderContext } from "./ProviderContext";

export function ProviderHomePage(): React.JSX.Element {
  const { provider } = useProviderContext();

  return <section className="provider-home">
    <div className="provider-home__intro">
      <p className="provider-landing__eyebrow">PROVIDER WORKSPACE</p>
      <h1>Keep your service ready.</h1>
      <p>Manage your business profile, approved offerings, and tools from one place.</p>
    </div>
    <div className="provider-home__grid">
      <Card title="Business profile" subtitle="Your provider identity is saved and ready to manage.">
        <strong className="provider-home__value">{provider?.name}</strong>
        <button className="button button--secondary" type="button" onClick={() => navigate("/provider/profile")}>View profile</button>
      </Card>
      <Card title="Offerings" subtitle="Choose the services you are approved to provide.">
        <button className="button button--secondary" type="button" onClick={() => navigate("/provider/offerings")}>View offerings</button>
      </Card>
      <Card title="Business tools" subtitle="Use the platform tools enabled for your provider account.">
        <button className="button button--secondary" type="button" onClick={() => navigate("/provider/tools")}>View tools</button>
      </Card>
    </div>
  </section>;
}
