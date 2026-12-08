/** Collect a cursor resource when the screen needs a complete catalog or count. */
export async function collectPages<T>(load: (cursor?: string) => Promise<{ items: T[]; nextCursor?: string }>, signal?: AbortSignal): Promise<T[]> {
  const items: T[] = [];
  const seen = new Set<string>();
  let cursor: string | undefined;
  do {
    signal?.throwIfAborted();
    const page = await load(cursor);
    signal?.throwIfAborted();
    if (!Array.isArray(page.items)) throw new Error("Invalid list response.");
    items.push(...page.items);
    cursor = page.nextCursor || undefined;
    if (cursor && seen.has(cursor)) throw new Error("Invalid repeated pagination cursor.");
    if (cursor) seen.add(cursor);
  } while (cursor);
  return items;
}
