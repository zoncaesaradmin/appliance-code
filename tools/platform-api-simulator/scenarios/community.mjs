export const account = "default-operator-account";
export const zone = { id: "pilot-zonity", name: "Greenwood Residency", distance_km: 2.4 };

export const personas = {
  customer: { audience: "customer", user: "11111111111111111111111111111111", phone: "+12025550101", home: "/app/offerings" },
  provider: { audience: "provider", user: "22222222222222222222222222222222", phone: "+12025550102", home: "/provider/work", workType: "service-provider" },
  newcomer: { audience: "customer", user: "44444444444444444444444444444444", phone: "+12025550104", home: "/app" },
  "new-provider": { audience: "provider", user: "55555555555555555555555555555555", phone: "+12025550105", home: "/provider/profile" },
  "new-office": { audience: "provider", user: "44444444444444444444444444444444", phone: "+12025550104", home: "/provider/profile" },
  office: { audience: "provider", user: "33333333333333333333333333333333", phone: "+12025550103", home: "/provider/office", workType: "office" },
};

export function fixturePrincipal(persona) {
  return {
    "x-appliance-auth-audience": persona.audience,
    "x-appliance-auth-domain": "application",
    "x-appliance-auth-method": "mobile_otp",
    "x-appliance-operator-account-id": account,
    "x-appliance-operator-user-id": persona.user,
    "x-appliance-channel-id": persona.audience + "-web",
  };
}

export function officeAssignment(hasBills) {
  return {
    work_type: "office", zonities: [{ id: zone.id, name: zone.name, role: "admin" }],
    eligible_zonities: [], apps: hasBills ? ["bills"] : [], has_active_membership: true,
  };
}

export function officeContext(method, includeRoster) {
  return {
    app: "bills", account, user: personas.office.user, method,
    zonity: { id: zone.id, name: zone.name },
    permissions: ["office.app.use", "office.app.manage", "office.roster.read"],
    ...(includeRoster && { roster: { zonity_name: zone.name, members: [
      { id: personas.customer.user, phone_suffix: "0101" },
    ] } }),
  };
}
