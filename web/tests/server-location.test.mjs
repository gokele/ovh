import { after, test } from "node:test";
import assert from "node:assert/strict";
import { fileURLToPath } from "node:url";
import { createElement as h } from "react";
import { renderToStaticMarkup as render } from "react-dom/server";
import { createServer } from "vite";

const vite = await createServer({ configFile: false, root: fileURLToPath(new URL("..", import.meta.url)),
  resolve: { alias: { "@": fileURLToPath(new URL("../src", import.meta.url)) } },
  server: { middlewareMode: true, hmr: false, ws: false }, appType: "custom" });
after(() => vite.close());
const { readServerLocation, compareServerLocations } = await vite.ssrLoadModule("/src/lib/server-location.ts");
const { ServerLocationCard } = await vite.ssrLoadModule("/src/components/server-control/ServerLocationCard.tsx");
const { default: i18n } = await vite.ssrLoadModule("/src/i18n/index.ts");
const fixture = (dc, rack, error) => readServerLocation({ datacenter: dc, rack, error });
const a = fixture("gra1", "Demo/A-01");

for (const [description, b, expected] of [
  ["datacenter display case does not change rack identity", fixture("GRA1", "Demo/A-01"), "sameRack"],
  ["same site, different full rack IDs", fixture("gra1", "Demo/A-02"), "differentRack"],
  ["different site even if rack labels coincide", fixture("gra2", "Demo/A-01"), "differentDc"],
  ["exact site codes, no city prefix match", fixture("gra04", "Demo/A-01"), "differentDc"],
  ["no rack", fixture("gra1", undefined), "rackUnknown"],
  ["missing datacenter cannot be inferred from rack", fixture(null, "Demo/A-01"), "dcUnknown"],
  ["invalid rack type", fixture("gra1", 12), "rackUnknown"],
  ["failed detail is not trustworthy", fixture("gra1", "Demo/A-01", "detail unavailable"), "dcUnknown"],
]) {
  test(description, () => { assert.equal(compareServerLocations(a, b), expected); assert.equal(compareServerLocations(b, a), expected); });
}

test("two missing values cannot match, including legacy API placeholders", () => {
  for (const missing of [null, undefined, false, 0, "", " ", "N/A", "n/a", "NA", "Unknown", "—", "--", "null"]) {
    assert.equal(compareServerLocations(fixture(missing, "1"), fixture(missing, "1")), "dcUnknown");
    assert.equal(compareServerLocations(fixture("gra1", missing), fixture("gra1", missing)), "rackUnknown");
  }
  assert.equal(fixture("gra1", "R-01").rack, "R-01");
  assert.notEqual(compareServerLocations(fixture("gra1", "07"), fixture("gra1", "7")), "sameRack");
});

for (const lang of ["zh", "en"]) {
  test(`card uses existing data without a QueryClient; no self-comparison or private rack in markup (${lang})`, async () => {
    await i18n.changeLanguage(lang);
    const x = { serviceName: "fixture-a", name: "Demo A", datacenter: "gra1", rack: "PRIVATE-RACK-041" };
    const y = { ...x, serviceName: "fixture-b", name: "Demo B" };
    const draw = (servers, hidden) => render(h(ServerLocationCard, { server: x, servers, hidden }));
    const text = i18n.t("maint.overview.location.compare");
    const single = draw([x], false), multi = draw([x,y], false), masked = draw([x,y], true);
    assert.ok(single.includes("GRA1") && single.includes(x.rack)); assert.ok(!single.includes(text));
    assert.ok(multi.includes(text) && multi.includes(x.rack));
    assert.ok(masked.includes(text) && masked.includes(i18n.t("maint.overview.location.hidden")) && !masked.includes(x.rack));
    assert.ok(!multi.includes("maint.overview.location."));
  });
}
