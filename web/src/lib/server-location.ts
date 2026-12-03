import type { OwnedServer } from "@/hooks/use-server-control";

type Source = Pick<OwnedServer, "datacenter" | "rack" | "error">;
export type ServerLocation = { dc?: string; rack?: string };

// Never compare UI placeholders (the older list API defaults missing fields to N/A).
function reported(value: unknown): string | undefined {
  if (typeof value !== "string" || !value || value.trim() !== value) return undefined;
  return /^(?:n\/?a|unknown|null|none|undefined|not available|unspecified|[-–—]+)$/i.test(value) ? undefined : value;
}

export function readServerLocation(server: Source): ServerLocation {
  if (server.error) return {};
  // Datacenter enums are case-insensitive for display. Rack IDs are opaque strings.
  return { dc: reported(server.datacenter)?.toUpperCase(), rack: reported(server.rack) };
}

export function compareServerLocations(a: ServerLocation, b: ServerLocation) {
  if (!a.dc || !b.dc) return "dcUnknown";
  if (a.dc !== b.dc) return "differentDc";
  if (!a.rack || !b.rack) return "rackUnknown";
  return a.rack === b.rack ? "sameRack" : "differentRack";
}
