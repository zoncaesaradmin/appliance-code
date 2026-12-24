import { readFileSync } from "node:fs";
import type { Route } from "@playwright/test";

const jpeg = readFileSync(new URL("../../../offering-svc/internal/commerce/seed/water-can.jpg", import.meta.url));

type Advertisement = {
  id: string; title: string; href: string; enabled: boolean; sponsored: boolean; has_image: boolean; version: number; image_url?: string;
};

const starter: Advertisement[] = [
  { id: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", title: "Water can delivery", href: "/app/offerings/water-can", enabled: true, sponsored: false, has_image: true, version: 1 },
  { id: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", title: "Bills", href: "/app/offerings/bills", enabled: true, sponsored: false, has_image: true, version: 1 }
];

export function operatorAdvertisementsFixtures() {
  let library = starter.map(item => ({ ...item, image_url: `/api/v1/operator/advertisements/${item.id}/image` }));
  const lists = new Map<string, { version: number; advertisements: Array<Advertisement & { sort_order: number; assigned: boolean }> }>([
    ["greenwood", { version: 1, advertisements: library.map((item, index) => ({ ...item, sort_order: index, assigned: true })) }]
  ]);

  return async (route: Route, url: URL) => {
    const method = route.request().method();
    const path = url.pathname;
    const reply = async (json: unknown, status = 200) => {
      await route.fulfill({ status, json });
      return true;
    };
    if (path === "/api/v1/operator/providers/zonity-administrators" && method === "GET") {
      const term = (url.searchParams.get("q") ?? "").toLowerCase();
      const zonities = [{ id: "greenwood", name: "Greenwood Residency", revision: "unassigned" },
        { id: "oak-court", name: "Oak Court", revision: "unassigned" }];
      return reply({ zonities: zonities.filter(zone => zone.name.toLowerCase().includes(term)) });
    }
    if (path === "/api/v1/operator/advertisements" && method === "GET") return reply({ advertisements: library });
    if (path === "/api/v1/operator/advertisements" && method === "POST") {
      const body = route.request().postDataJSON() as Pick<Advertisement, "title" | "href" | "enabled" | "sponsored">;
      const created = {
        id: "cccccccccccccccccccccccccccccccc", ...body, has_image: false, version: 1
      };
      library = [...library, created];
      return reply(created, 201);
    }
    const image = /^\/api\/v1\/operator\/advertisements\/([0-9a-f]{32})\/image$/.exec(path);
    if (image && method === "GET") {
      await route.fulfill({ status: 200, contentType: "image/jpeg", body: jpeg });
      return true;
    }
    if (image && method === "PUT") {
      const item = library.find(item => item.id === image[1]);
      if (!item) return reply({ title: "Advertisement not found" }, 404);
      const updated = { ...item, has_image: true, version: item.version + 1, image_url: path };
      library = library.map(row => row.id === updated.id ? updated : row);
      return reply(updated);
    }
    const advertisement = /^\/api\/v1\/operator\/advertisements\/([0-9a-f]{32})$/.exec(path);
    if (advertisement && method === "PATCH") {
      const item = library.find(item => item.id === advertisement[1]);
      if (!item) return reply({ title: "Advertisement not found" }, 404);
      const body = route.request().postDataJSON() as Partial<Advertisement>;
      if (body.version !== item.version) return reply({ title: "Advertisement changed" }, 409);
      const updated = { ...item, ...body, version: item.version + 1 };
      library = library.map(row => row.id === updated.id ? updated : row);
      return reply(updated);
    }
    if (advertisement && method === "DELETE") {
      library = library.filter(item => item.id !== advertisement[1]);
      for (const [id, current] of lists) {
        const advertisements = current.advertisements.filter(item => item.id !== advertisement[1]);
        if (advertisements.length !== current.advertisements.length) lists.set(id, { version: current.version + 1, advertisements });
      }
      await route.fulfill({ status: 204 });
      return true;
    }
    const zonity = /^\/api\/v1\/operator\/zonities\/([^/]+)\/advertisements$/.exec(path);
    if (zonity && method === "GET") {
      const current = lists.get(zonity[1]) ?? { version: 1, advertisements: library.map((item, index) => ({ ...item, sort_order: index, assigned: true })) };
      lists.set(zonity[1], current);
      return reply({ geo_zone_id: zonity[1], version: current.version, advertisements: current.advertisements });
    }
    if (zonity && method === "PUT") {
      const body = route.request().postDataJSON() as { version: number; advertisements: Array<{ id: string; enabled?: boolean }> };
      const current = lists.get(zonity[1]);
      if (!current || current.version !== body.version) return reply({ title: "Advertisement list changed", status: 409 }, 409);
      const advertisements = body.advertisements.map((item, index) => {
        const found = library.find(entry => entry.id === item.id)!;
        return { ...found, sort_order: index, assigned: item.enabled !== false };
      });
      const saved = { version: current.version + 1, advertisements };
      lists.set(zonity[1], saved);
      return reply({ geo_zone_id: zonity[1], version: saved.version, advertisements });
    }
    return undefined;
  };
}
