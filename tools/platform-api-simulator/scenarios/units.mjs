// Local synthetic directory state for the same preview/publish and member
// selection contract. Production validation is exercised in PostgreSQL tests.
import { randomUUID } from "node:crypto";
const id = () => randomUUID().replaceAll("-", "");
const key = value => value.trim().toUpperCase();
const pair = (prefix, suffix) => `${key(prefix)}-${key(suffix)}`;
const compare = (a,b) => a.localeCompare(b, "en", { numeric: true });
const valid = value => typeof value === "string" && value.trim() && !/[-\x00-\x1f]/.test(value);
const numeric = value => /^\d+$/.test(value) && BigInt(value)>0n ? BigInt(value).toString().padStart(3,"0") : undefined;
function range({from,to,text=""}, suffix) {
  from=from.trim(); to=to.trim();
  if (!suffix && !text) {
    if (!valid(from) || !valid(to)) throw new Error("Invalid prefix");
    if (from === to) return [from];
    if (/^[A-Z]$/.test(from) && /^[A-Z]$/.test(to) || /^[a-z]$/.test(from) && /^[a-z]$/.test(to)) {
      const start=from.charCodeAt(0), end=to.charCodeAt(0);
      if (end < start) throw new Error("Invalid prefix range");
      return Array.from({length:end-start+1},(_,i)=>String.fromCharCode(start+i));
    }
    const startText=from.replace(/\d+$/, ""), endText=to.replace(/\d+$/, "");
    if (startText!==endText) throw new Error("Invalid prefix range");
    text=startText; from=from.slice(text.length); to=to.slice(text.length);
  }
  if (!/^\d+$/.test(from) || !/^\d+$/.test(to) || (suffix && text)) throw new Error("Invalid range");
  const start=BigInt(from), end=BigInt(to);
  if (start<=0n || end<start || end-start>=10000n) throw new Error("Invalid range");
  const width=suffix?3:from.startsWith("0")?from.length:to.startsWith("0")?to.length:0;
  return Array.from({length:Number(end-start+1n)},(_,i)=>text+(start+BigInt(i)).toString().padStart(width,"0"));
}
export function unitDirectoryScenario() {
  const directories=new Map(), selections=new Map(), reports=new Map();
  const read=zone=>structuredClone(directories.get(zone)||{revision:0,layout:"",premises:[]});
  const pending=zone=>[...reports.values()].filter(r=>r.zone===zone&&!r.resolved).map(({id,prefix,suffix,name})=>({id,prefix,suffix,name}));
  const names=(d)=>d.premises.flatMap(p=>p.units.map(u=>({id:u.id,name:`${p.code}-${u.portion}`,prefix:p.code,...(u.retired?{retired:true}:{})}))).sort((a,b)=>compare(a.name,b.name));
  const selectedKey=(zone,user)=>`${zone}/${user}`;
  const selected=(zone,user)=>names(read(zone)).find(u=>u.id===selections.get(selectedKey(zone,user)));
  const view=(zone)=>({...read(zone),reports:pending(zone)});
  function manage(zone,input,reply,problem){
    const current=read(zone);
    if(!input)return reply(200,view(zone));
    if(input.revision!==current.revision)return problem(409,"The directory changed.");
    try {
      const draft=structuredClone(input), rule=draft.generate;
      if(!["apartment","plotted"].includes(draft.layout)||current.revision&&draft.layout!==current.layout)throw new Error("Invalid layout");
      if(rule){
        if(!draft.preview)throw new Error("Review a preview first");
        const prefixes=[...(rule.prefixes||[]),...(rule.all_prefixes?draft.premises.map(p=>p.code):[]),...(rule.prefix_ranges||[]).flatMap(r=>range(r,false))];
        const numericRanges=(rule.suffix_ranges||[]).flatMap(r=>range(r,true));
        const suffixes=[...(rule.suffixes||[]),...numericRanges];
        if(!prefixes.length||prefixes.length>10000||suffixes.length>10000)throw new Error("Invalid range");
        const byPrefix=new Map(draft.premises.map(p=>[key(p.code),p]));
        let count=draft.premises.reduce((n,p)=>n+p.units.length,0);
        const excluded=new Set((draft.excluded||[]).map(p=>pair(p.prefix,p.suffix)));
        const numericExcluded=new Set((draft.excluded||[]).filter(p=>numeric(p.suffix)).map(p=>pair(p.prefix,numeric(p.suffix))));
        for(const raw of new Set(prefixes)){
          if(!valid(raw))throw new Error("Invalid prefix");const code=raw.trim();
          if(draft.excluded_prefixes?.some(p=>key(p)===key(code)))continue;
          let premise=byPrefix.get(key(code));if(!premise){premise={code,units:[]};draft.premises.push(premise);byPrefix.set(key(code),premise);}
          const existing=new Set(premise.units.map(u=>key(u.portion)));
          const numericExisting=new Set(premise.units.map(u=>numeric(u.portion)).filter(Boolean));
          for(const rawSuffix of new Set(suffixes)){
            const portion=draft.suffix_format==="numeric"?numeric(rawSuffix):rawSuffix.trim();
            if(!valid(portion))throw new Error("Invalid suffix");
            if(existing.has(key(portion))||excluded.has(pair(code,portion))||
               numericRanges.includes(portion)&&(numericExisting.has(portion)||numericExcluded.has(pair(code,portion))))continue;
            premise.units.push({portion});existing.add(key(portion));count++;
            if(draft.premises.length>2000||count>10000)throw new Error("Directory too large");
          }
        }
        draft.rules=[...(draft.rules||[]),rule];
      }
      if(!draft.premises.length)throw new Error("Add a prefix");
      const preview=!!draft.preview;
      delete draft.generate;delete draft.preview;delete draft.reports;
      draft.premises.sort((a,b)=>compare(a.code,b.code));
      for(const p of draft.premises){if(!valid(p.code))throw new Error("Invalid prefix");if(!preview&&!p.id)p.id=id();p.units.sort((a,b)=>compare(a.portion,b.portion));for(const u of p.units){if(!valid(u.portion))throw new Error("Invalid suffix");if(!preview&&!u.id)u.id=id();u.name=`${p.code}-${u.portion}`;}}
      if(!preview){draft.revision++;directories.set(zone,draft);const active=new Set(names(draft).filter(u=>!u.retired).map(u=>key(u.name)));for(const r of reports.values())if(r.zone===zone&&active.has(key(r.name)))r.resolved=true;}
      return reply(200,{...draft,reports:pending(zone)});
    } catch {return problem(400,"Check unit prefixes, suffixes and ranges.");}
  }
  function customer(zone,user,method,input,query,reply,problem){
    const d=read(zone), all=names(d), active=all.filter(u=>!u.retired);
    if(method==="GET"){
      const prefixes=d.premises.map(p=>p.code).filter(p=>!d.excluded_prefixes?.includes(p));
      const term=(query.get("q")||"").toLowerCase(),prefix=query.get("prefix"), filtered=active.filter(u=>(!prefix||u.prefix===prefix)&&u.name.toLowerCase().includes(term));
      const offset=Number(query.get("offset")||0),limit=Number(query.get("limit")||filtered.length||1);
      return reply(200,{prefixes,suffix_format:d.suffix_format||"local",units:filtered.slice(offset,offset+limit),selected:selected(zone,user),total:filtered.length,...(offset+limit<filtered.length?{next_offset:offset+limit}:{})});
    }
    if(method==="PUT"){
      const unit=active.find(u=>u.id===input.unit_id);if(!unit)return problem(409,"Unit unavailable.");
      selections.set(selectedKey(zone,user),unit.id);return reply(200,unit);
    }
    const prefix=d.premises.find(p=>key(p.code)===key(input.prefix||""))?.code;
    const suffix=d.suffix_format==="numeric"?numeric(input.suffix||""):input.suffix;
    if(!prefix||!valid(suffix)||d.excluded_prefixes?.includes(prefix))return problem(400,"Invalid unit name.");
    const existing=active.find(u=>key(u.name)===pair(prefix,suffix));if(existing)return reply(200,{reported:false,unit:existing});
    const reportKey=`${zone}/${user}/${pair(prefix,suffix)}`;
    if(!reports.has(reportKey))reports.set(reportKey,{id:id(),zone,prefix,suffix,name:`${prefix}-${suffix}`});
    return reply(200,{reported:true});
  }
  return { manage, customer, published: zone=>read(zone).revision>0, selected };
}
