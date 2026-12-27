// Synthetic, local fixture for the shared payment-page contract. The platform's
// PostgreSQL integration tests exercise the real receipt/reconciliation store.
import { randomUUID } from "node:crypto";
import { personas, zone } from "./community.mjs";
import { provider } from "./water-can.mjs";
const id = () => randomUUID().replaceAll("-", "");
const now = () => new Date().toISOString();
const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jA2sAAAAASUVORK5CYII=", "base64");
export function paymentScenario(water) {
  const options = new Map(), contexts = new Map(), receipts = new Map(), credits = new Map();
  const scopeOf = o => `${o.payee_kind}/${o.payee_id}`;
  const choices = (scope, app) => [...options.values()].filter(o => o.scope === scope && (!app || o.enabled && o.apps.includes(app))).map(({scope:_,...o})=>o);
  const view = (c, customer) => ({context:c, options:choices(scopeOf(c),customer?c.app:undefined), receipts:receipts.get(c.id)});
  const lookup = p => [...contexts.values()].find(c => scopeOf(c)===scopeOf(p) && c.app===p.app && c.business_ref===p.business_ref && c.customer_id===p.customer_id);
  const open = p => {
    let c=lookup(p); if (!c) { c={...p,id:id()}; contexts.set(c.id,c);receipts.set(c.id,[]); }
    else if(c.partial)c.due_minor=p.due_minor;
    return c;
  };
  const error = (reply,status=400) => reply(status,{title:"Payment fixture could not apply the request."});
  function start(c,input,actor,method="upi",origin="customer") {
    const list=receipts.get(c.id), prior=list.find(r=>r.key===input.key);if(prior)return prior;
    const o=options.get(input.option_id);
    if(input.amount_minor<=0||input.amount_minor>c.due_minor||(!c.partial&&input.amount_minor!==c.due_minor)|| (origin==="customer"&&(!o||!o.enabled||!o.apps.includes(c.app)||o.scope!==scopeOf(c))))return;
    const r={id:id(),context_id:c.id,key:input.key,amount_minor:input.amount_minor,method,origin,initiated_by:actor,initiated_at:now(),option_id:o?.id,upi_id:o?.upi_id,recipient_name:o?.recipient_name,state:"started",reference:input.reference,has_evidence:false};list.push(r);return r;
  }
  function confirm(c,r,actor,source="provider"){
    if(r.state==="confirmed")return r;if(r.state==="reversed"||r.amount_minor>c.due_minor)return;
    if(r.reference&&[...receipts.values()].flat().some(other=>other.id!==r.id&&other.reference===r.reference&&other.state==="confirmed"))return;
    if(c.app==="water-can"&&!water().applyPayment(r))return;
    c.due_minor-=r.amount_minor;Object.assign(r,{state:"confirmed",confirmed_by:actor,confirmation:source,received_at:now(),confirmed_at:now()});return r;
  }
  function customer(path,method,input,query,persona,reply,res){
    const [key,action]=path.split("/");const c=contexts.get(key);if(!c||c.customer_id!==persona.user)return error(reply,403);
    if(!action&&method==="GET")return reply(200,view(c,true));
    if(action==="qr"&&method==="GET"&&choices(scopeOf(c),c.app).some(o=>o.id===query.get("option_id")))return res.writeHead(200,{"Content-Type":"image/png"}).end(png);
    if(action==="start"&&method==="POST"){const r=start(c,input,persona.user);if(!r)return error(reply,409);return reply(200,{...r,upi_uri:`upi://pay?${new URLSearchParams({pa:"fixture-payment@invalid",pn:"Simulator only",am:(r.amount_minor/100).toFixed(2),cu:"INR",tr:r.id})}`});}
    if(action==="report"&&method==="POST"){const r=receipts.get(c.id).find(r=>r.id===input.receipt_id&&r.origin==="customer"&&r.state!=="confirmed");if(!r||(!input.reference&&!input.image))return error(reply);Object.assign(r,{state:"reported",reference:input.reference||r.reference,has_evidence:!!input.image});return reply(200,r);}
    return error(reply,404);
  }
  function collect(path,method,input,scope,actor,reply,res){
    if(path==="options"&&method==="GET")return reply(200,choices(scope));
    if(path==="options"&&method==="POST"){if(input.inspect_only)return reply(200,{...input,upi_id:"preview@upi",recipient_name:"Fixture merchant"});let o=options.get(input.id);if(o&&o.scope!==scope)return error(reply,403);o={...input,id:o?.id||id(),scope,revision:(o?.revision||0)+1};options.set(o.id,o);return reply(200,o);}
    if(path==="contexts"&&method==="GET")return reply(200,[...contexts.values()].filter(c=>scopeOf(c)===scope));
    if(path==="credits"&&method==="GET")return reply(200,[...credits.values()].filter(c=>c.scope===scope));
    if(path==="credits"&&method==="POST"){const o=options.get(input.option_id);if(o?.scope!==scope)return error(reply,403);const rows=input.csv.trim().split(/\r?\n/).slice(1);const output=[];for(const row of rows){const [reference,amount,date]=row.split(",");let credit=credits.get(reference);if(!credit){credit={id:id(),scope,option_id:o.id,reference,amount_minor:Number(amount),received_at:date};credits.set(reference,credit);}for(const c of contexts.values()){const r=receipts.get(c.id).find(r=>r.reference===reference&&r.amount_minor===credit.amount_minor&&r.option_id===o.id&&r.state!=="reversed");if(r&&scopeOf(c)===scope&&confirm(c,r,actor,"report"))credit.receipt_id=r.id;}output.push(credit);}return reply(200,output);}
    const [,key,action]=path.split("/");const c=contexts.get(key);if(!c||scopeOf(c)!==scope)return error(reply,403);
    if(!action&&method==="GET")return reply(200,view(c,false));
    if(action==="record"&&["POST","PATCH"].includes(method)){const r=start(c,input,actor,input.method,"provider");return r&&confirm(c,r,actor)?reply(200,r):error(reply,409);}
    const r=receipts.get(c.id).find(r=>r.id===input.receipt_id);
    if(action==="confirm"&&method==="POST")return r&&confirm(c,r,actor)?reply(200,r):error(reply,409);
    if(action==="reverse"&&method==="POST"&&r?.state==="confirmed"){if(c.app==="water-can")water().reversePayment(r);c.due_minor+=r.amount_minor;r.state="reversed";return reply(200,r);}
    if(action==="match"&&method==="POST"){const credit=[...credits.values()].find(c=>c.id===input.credit_id);if(!r||!credit||credit.amount_minor!==r.amount_minor||credit.scope!==scope||credit.receipt_id&&credit.receipt_id!==r.id)return error(reply,409);r.reference=credit.reference;if(!confirm(c,r,actor,"report"))return error(reply,409);credit.receipt_id=r.id;return reply(200,credit);}
    if(action==="history"&&method==="GET")return reply(200,[]);
    if(action==="evidence"&&method==="GET")return res.writeHead(200,{"Content-Type":"image/png"}).end(png);
    return error(reply,404);
  }
  return {
    waterOpen(input,persona,reply){const payable=water().paymentContext(input,persona);return payable?reply(200,open(payable)):error(reply,404);},
    customer, collect,
    internal(path,method,input,query,grant,reply,res){const persona=grant?.persona;if(!persona||grant.method!==method)return error(reply,403);const scope=`office/${grant.zonityID}`;if(path==="open"&&["POST","PATCH"].includes(method)){if(persona.audience==="customer"&&input.payee_id!==zone.id)return error(reply,403);return reply(200,open({...input,customer_id:persona.audience==="customer"?persona.user:input.customer_id,app:"bills",payee_id:zone.id,payee_kind:"office"}));}
      if(path==="effects"&&method==="GET"){const refs=query.getAll("business_ref");const result=[...contexts.values()].filter(c=>c.app==="bills"&&refs.includes(c.business_ref)&&(persona.audience==="customer"?c.customer_id===persona.user:scopeOf(c)===scope)).flatMap(c=>receipts.get(c.id).map(r=>({...r,business_ref:c.business_ref,customer_id:c.customer_id})));return reply(200,result);}
      if(path==="resolve"&&method==="GET"){const c=[...contexts.values()].find(c=>c.app==="bills"&&c.business_ref===query.get("business_ref")&&(persona.audience==="customer"?c.customer_id===persona.user:scopeOf(c)===scope));return reply(200,c?view(c,persona.audience==="customer"):{receipts:[]});}
      if(persona===personas.office&&path.startsWith("provider/"))return collect(path.slice(9),method,input,scope,persona.user,reply,res);return error(reply,403);}
  };
}
