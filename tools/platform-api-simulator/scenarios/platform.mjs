import { randomUUID } from "node:crypto";
import { account, officeAssignment, officeContext, personas, zone } from "./community.mjs";
import { geoScenario, validPosition } from "./geo.mjs";
import { unitDirectoryScenario } from "./units.mjs";
import { date, provider as waterProvider } from "./water-can.mjs";

const onboarding = "/api/app/v1/onboarding";
const providerAPI = "/api/provider/v1/provider";
const providerOffering = "/api/provider/v1/offering";
const office = "/api/provider/v1/office";
const operator = "/api/v1/operator";
const seedTime = date + "T00:00:00Z";
const pendingID = "66666666666666666666666666666666";
const id = () => randomUUID().replaceAll("-", "");

function profile(properties, timestamp) {
  return { active: true, description: "", provider_type: "external", managed_zonities: [],
    operator_account_id: account, created_at: timestamp, updated_at: timestamp, ...properties };
}

function catalogEntry(slug, name) {
  return { slug, name, description: "", provider_type: "external", enabled: true, runnable: true,
    menu_enabled: slug === "water-can", version: 1, updated_at: seedTime, authorized_actions: ["set_availability"] };
}

export function platformScenario(hasBills) {
  const geo = geoScenario(account);
  const units = unitDirectoryScenario();
  const memberships = new Map([[personas.customer.user, [{
    zone_id: zone.id, zone_type: "residential", name: zone.name, operator_account_id: account, membership_type: "resident",
  }]]]);
  const cedarRepairs = profile({ id: pendingID, name: "Cedar Repairs" }, seedTime);
  const providers = new Map([
    [personas.provider.user, profile({ ...waterProvider, settings: { business: { time_zone: "UTC" } } }, seedTime)],
  ]);
  const assignments = new Map();
  const appointments = new Map();
  const membershipRequests = new Map();
  const catalog = [catalogEntry("water-can", "Water Can"), catalogEntry("repairs", "Home repairs")];
  const requests = new Map([[pendingID, {
    id: pendingID, provider_id: cedarRepairs.id, provider_name: cedarRepairs.name, operator_account_id: account,
    catalog_slug: "repairs", requested_by: pendingID, request_reason: "", suspended: false, current: true,
    authorized_actions: ["approve", "reject"], status: "pending", version: 1, enabled: false, requested_at: seedTime, updated_at: seedTime,
  }]]);

  const workType = persona => persona.workType ?? (providers.has(persona.user) ? "service-provider" :
    assignments.has(persona.user) ? "office" : "");
  const memberOf = actor => (memberships.get(actor.user) ?? []).flatMap(member => {
    const unitInfo=units.published(member.zone_id)?{has_unit_directory:true,unit_name:units.selected(member.zone_id,actor.user)?.name}:{};
    if (member.zone_id === zone.id) return [{...member,...unitInfo}];
    const current = geo.zones.get(member.zone_id);
    return current ? [{ ...member, ...unitInfo, name: current.name, zone_type: current.zone_type }] : [];
  });
  const providerRows = () => [...providers.values(), cedarRepairs].sort((a, b) => a.name.localeCompare(b.name));
  const pending = () => [...requests.values()].filter(row => row.current && row.status === "pending");
  const profileContext = actor => {
    const current = providers.get(actor.user);
    return { user_id: actor.user, providers: current ? [current] : [],
      ...(current && { selected_provider_id: current.id, role: "provider-admin" }) };
  };
  const eligible = actor => memberOf(actor).filter(member => member.membership_type === "resident" &&
    geo.zones.has(member.zone_id) && ![...assignments.values()].some(item => item.id === member.zone_id))
    .map(member => ({ id: member.zone_id, name: geo.zones.get(member.zone_id).name }));
  const currentOffice = actor => {
    if (actor === personas.office) return officeAssignment(hasBills);
    const selected = assignments.get(actor.user);
    const active = selected && geo.zones.get(selected.id);
    return { work_type: workType(actor) === "office" ? "office" : "",
      zonities: active ? [{ ...selected, name: active.name }] : [],
      eligible_zonities: workType(actor) === "" ? eligible(actor) : [],
      apps: hasBills ? ["bills"] : [], has_active_membership: memberOf(actor).length > 0,
      requests: [...appointments.values()].filter(item => item.user_id === actor.user).map(({phone,...item})=>item) };
  };

  function billingOffice(actor, zonityID, method, includeRoster) {
    if (actor === personas.office && zonityID === zone.id) return officeContext(method, includeRoster);
    const assignment = assignments.get(actor.user);
    const current = assignment?.id === zonityID && geo.zones.get(zonityID);
    if (!current) return;
    const result = { app: "bills", account, user: actor.user, method, zonity: { id: current.id, name: current.name },
      permissions: ["office.app.use", "office.app.manage", "office.roster.read"] };
    if (includeRoster) result.roster = { zonity_name: current.name, members: Object.values(personas)
      .filter(persona => persona.audience === "customer" && memberOf(persona).some(item => item.zone_id === zonityID))
      .map(persona => ({ id: persona.user, phone_suffix: persona.phone.slice(-4) })) };
    return result;
  }

  function findNearby({ input, actor, reply, problem }) {
    const { latitude, longitude, radius_km: radius = 10, offset = 0 } = input;
    const position = [longitude, latitude];
    if (!validPosition(position) || !Number.isFinite(radius) || radius <= 0 || radius > 10 ||
        !Number.isSafeInteger(offset) || offset < 0 || offset > 100_000) return problem(400, "Invalid discovery location.");
    const nearby = geo.nearby(position, radius);
    const zones = nearby.slice(offset, offset + 5);
    return reply(200, { zones, application_user_id: actor.user, audience: "customer",
      ...(offset + 5 < nearby.length && { next_offset: offset + 5 }) });
  }

  function join({ input, actor, reply, problem }) {
    const { latitude, longitude, zone_id, membership_type } = input;
    const position = [longitude, latitude];
    const selected = validPosition(position) && geo.nearby(position, 10).find(row => row.id === zone_id);
    if (!selected || !["resident", "non_resident"].includes(membership_type) ||
        (selected.zone_type === "commercial" && membership_type !== "non_resident")) return problem(400, "Select a nearby Zonity and membership type.");
    const existing = memberOf(actor);
    if (existing.some(member => member.zone_id === zone_id)) return problem(409, "You are already a member.", "already_member");
    const { zone_type, name, operator_account_id, distance_km } = selected;
    const requestKey = actor.user + "/" + zone_id;
    const previous = membershipRequests.get(requestKey);
    if (previous) {
      return previous.membership_type === membership_type ? reply(200, previous) : problem(409, "A different membership type was requested.");
    }
    if ([...assignments.values()].some(item => item.id === zone_id)) {
      const request = { zone_id, zone_type, membership_type, status: "pending", approval_mode: "manual", distance_km };
      membershipRequests.set(requestKey, request);
      return reply(201, request);
    }
    memberships.set(actor.user, [...existing, { zone_id, zone_type, name, operator_account_id, membership_type }]);
    return reply(201, { zone_id, zone_type, membership_type, status: "approved", approval_mode: "auto_no_admin", distance_km });
  }

  function saveProvider({ input, actor, id: providerID, reply, problem }) {
    const previous = providers.get(actor.user);
    if (workType(actor) === "office") return problem(403, "This phone is enrolled in the Zonity Admin Team.");
    if (providerID && previous?.id !== providerID) return problem(404, "Provider not found.");
    if (!providerID && previous) return problem(409, "Provider setup is already complete.");
    if (input.provider_type !== undefined && input.provider_type !== "external") {
      return problem(400, "This scenario supports external Service Provider profiles.");
    }
    const name = input.name ?? previous?.name;
    const description = input.description ?? previous?.description ?? "";
    if (typeof name !== "string" || !name.trim() || name.trim().length > 160 ||
        typeof description !== "string" || description.length > 2000) return problem(400, "Enter a valid provider profile.");
    const now = new Date().toISOString();
    const current = { ...(previous ?? profile({ id: id() }, now)), name: name.trim(), description: description.trim(), updated_at: now };
    providers.set(actor.user, current);
    return reply(providerID ? 200 : 201, current);
  }

  function setCatalog({ input, reply, problem }) {
    if (!Array.isArray(input.offerings) || !input.offerings.length) return problem(400, "No catalog entries were supplied.");
    const changes = new Map();
    for (const entry of input.offerings) {
      const row = catalog.find(item => item.slug === entry?.slug && (!entry.provider_type || item.provider_type === entry.provider_type));
      if (!row) return problem(404, "Product or service not found.");
      if (typeof entry.enabled !== "boolean" || changes.has(row)) return problem(400, "Invalid catalog change.");
      if (row.version !== entry.version) return problem(409, "The saved catalog changed.");
      if (row.enabled !== entry.enabled) changes.set(row, entry.enabled);
    }
    const updated_at = new Date().toISOString();
    for (const [row, enabled] of changes) Object.assign(row, { enabled, updated_at, version: row.version + 1 });
    return reply(200, { offerings: catalog });
  }

  function reviewRequest({ id, input, operator, reply, problem }) {
    const row = requests.get(id);
    if (!row) return problem(404, "Access request not found.");
    const reason = input.reason ?? "";
    if (!["approved", "rejected"].includes(input.status) || !Number.isInteger(input.version) ||
        typeof reason !== "string" || reason.length > 2000) return problem(400, "Invalid access decision.");
    if (row.status === input.status && row.reviewed_by === operator.operatorUserId &&
        row.review_reason === reason.trim() && row.version === input.version + 1) return reply(200, row);
    if (row.version !== input.version || row.status !== "pending") return problem(409, "The access request changed.");
    const now = new Date().toISOString();
    Object.assign(row, { status: input.status, enabled: input.status === "approved", updated_at: now, reviewed_at: now,
      reviewed_by: operator.operatorUserId, review_reason: reason.trim(), authorized_actions: [], version: row.version + 1 });
    return reply(200, row);
  }

  return { workType, billingOffice, routes: [
    ["GET", onboarding + "/memberships", "customer", ({ actor, reply }) => reply(200, { memberships: memberOf(actor) })],
    ["POST", onboarding + "/nearby", "customer", findNearby],
    ["POST", onboarding + "/join", "customer", join],
    ["GET", providerAPI + "/me", "provider", ({ actor, reply }) => reply(200, profileContext(actor))],
    ["GET", providerAPI + "/providers", "provider", ({ actor, reply }) => reply(200, { providers: profileContext(actor).providers })],
    ["POST", providerAPI + "/providers", "provider", saveProvider],
    ["GET", providerAPI + "/providers/{id}", "provider", ({ actor, id, reply, problem }) => {
      const current = providers.get(actor.user);
      return current?.id === id ? reply(200, current) : problem(404, "Provider not found.");
    }],
    ["PATCH", providerAPI + "/providers/{id}", "provider", saveProvider],
    ["GET", office, "provider", ({ actor, reply }) => reply(200, currentOffice(actor))],
    ...["GET","PATCH"].map(method=>[method,office+"/unit-directory","provider",({actor,input,query,reply,problem})=>{
      const ids=query.getAll("zonity_id");if(ids.length!==1||!ids[0])return problem(400,"Choose a Zonity.");
      if(!currentOffice(actor).zonities.some(item=>item.id===ids[0]&&item.role==="admin"))return problem(403,"Zonity admin access is required.","forbidden");
      return units.manage(ids[0],method==="PATCH"?input:undefined,reply,problem);
    }]),
    ...["GET","PATCH"].map(method=>[method,operator+"/providers/unit-directory","providers.manage",({input,query,reply,problem})=>{
      const zonity=query.get("zonity_id");if(!geo.zones.has(zonity))return problem(404,"Zonity not found.");
      return units.manage(zonity,method==="PATCH"?input:undefined,reply,problem);
    }]),
    ...["GET","PUT","POST"].map(method=>[method,onboarding+"/units","customer",({actor,input,query,reply,problem})=>{
      const zonity=query.get("zonity_id");if(!memberOf(actor).some(m=>m.zone_id===zonity))return problem(403,"Zonity membership required.");
      return units.customer(zonity,actor.user,method,input,query,reply,problem);
    }]),
    ["POST", office + "/setup", "provider", ({ actor, input, reply, problem }) => {
      if (workType(actor) === "office" && assignments.get(actor.user)?.id === input.zonity_id) return reply(200, { status: "approved" });
      const selected = workType(actor) === "" && eligible(actor).find(item => item.id === input.zonity_id);
      if (!selected) return problem(403, "You need an eligible resident membership.");
      if (![...appointments.values()].some(item=>item.zonity_id===selected.id && item.user_id===actor.user && item.status==="pending")){
        const request={id:id(),zonity_id:selected.id,user_id:actor.user,phone:actor.phone,role:"admin",status:"pending",requester_audience:"member",requested_at:new Date().toISOString()};
        appointments.set(request.id,request);
      }
      return reply(200, { status: "pending" });
    }],
    ["GET", providerOffering + "/operator-offerings", "provider", ({ actor, reply, next }) => {
      if (actor === personas.provider && catalog.find(row => row.slug === "water-can").enabled) return next();
      const offerings = catalog.filter(row => row.enabled).map(row => ({
        ...row, authorized_actions: [], participation: null,
      }));
      return reply(200, { offerings });
    }],
    ["GET", providerOffering + "/order-statistics", "provider", ({ actor, reply, next }) =>
      actor === personas.provider ? next() : reply(200, { commerce_enabled: true, reporting_time_zone: "UTC", offerings: [] })],
    ["GET", providerOffering + "/work", "provider", ({ actor, reply, next }) =>
      actor === personas.provider ? next() : reply(200, { orders: [], summary: { total: 0, in_progress: 0, completed: 0 } })],
    ["GET", "/api/offering/v1/advertisements", "customer", ({ actor, query, reply, next, problem }) => {
      if (actor === personas.customer) return next();
      const geo_zone_id = query.get("geo_zone_id");
      if (!memberOf(actor).some(member => member.zone_id === geo_zone_id)) return problem(403, "Zonity membership required.");
      return reply(200, { geo_zone_id, advertisements: [] });
    }],
    ["GET", "/api/offering/v1/menus", "customer", ({ actor, reply, next }) =>
      actor === personas.customer ? next() : reply(200, { menus: [], items: [] })],
    ["GET", "/api/offering/v1/cart", "customer", ({ actor, reply, next }) =>
      actor === personas.customer ? next() : reply(200, { lines: [], groups: [], version: 1 })],
    ["GET", "/api/offering/v1/purchases", "customer", ({ actor, reply, next }) =>
      actor === personas.customer ? next() : reply(200, { orders: [], summary: { total: 0, in_progress: 0, completed: 0 } })],
    ["GET", operator + "/overview", "providers.manage", ({ reply }) => reply(200, {
      pending_request_count: pending().length, provider_count: providerRows().length,
      provider_statistics_available: true, enabled_offering_count: catalog.filter(row => row.enabled).length,
      recent_pending_requests: pending().slice(0, 5),
    })],
    ["GET", operator + "/providers/zonity-administrators", "providers.manage", ({query,reply}) => {
      const q=(query.get("q")||"").toLowerCase();
      const zones=[...geo.zones.values()].filter(z=>z.zone_type==="residential" && z.name.toLowerCase().includes(q));
      return reply(200,{zonities:zones.map(z=>({id:z.id,name:z.name,revision:"unassigned"}))});
    }],
    ...["GET","POST"].map(method=>[method,operator+"/providers/zonity-office","providers.manage",({input,query,reply,problem})=>{
      const zonity=geo.zones.get(query.get("zonity_id"));
      if(!zonity)return problem(404,"Zonity unavailable.");
      if(method==="POST"){
        const request=appointments.get(input.request_id);
        if(!request || request.zonity_id!==zonity.id || request.status!=="pending")return problem(409,"Appointment decision changed.");
        if(input.action==="approve"){
          assignments.set(request.user_id,{id:zonity.id,name:zonity.name,role:request.role});
          request.status="approved";
        }else if(input.action==="reject"){
          request.status="rejected";
        }else return problem(400,"Unknown action.");
      }
      return reply(200,{zonity:{id:zonity.id,name:zonity.name},apps:hasBills?["bills"]:[],
        members:[...assignments.entries()].filter(([,v])=>v.id===zonity.id).map(([user_id,v])=>({user_id,role:v.role,eligible:true,phone:Object.values(personas).find(p=>p.user===user_id)?.phone})),
        requests:[...appointments.values()].filter(item=>item.zonity_id===zonity.id && item.status==="pending")});
    }]),
    ["GET", operator + "/providers", "providers.manage", ({ reply }) => reply(200, { providers: providerRows() })],
    ["GET", operator + "/offerings", "providers.manage", ({ reply }) => reply(200, { offerings: catalog })],
    ["PUT", operator + "/offerings", "providers.manage", setCatalog],
    ["GET", operator + "/offering-access-requests", "providers.manage", ({ query, reply }) =>
      reply(200, { requests: [...requests.values()].filter(row => !query.has("status") || query.get("status") === row.status) })],
    ["POST", operator + "/offering-access-requests/{id}", "providers.manage", reviewRequest],
    ...geo.routes,
  ] };
}
