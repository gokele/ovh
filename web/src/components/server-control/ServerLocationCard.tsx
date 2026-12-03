import { useState } from "react";
import { ArrowLeftRight, MapPin } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { OwnedServer } from "@/hooks/use-server-control";
import { aliasOf } from "@/hooks/use-server-aliases";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { compareServerLocations, readServerLocation } from "@/lib/server-location";

const K = "maint.overview.location";
type Props = { server: OwnedServer; servers: OwnedServer[]; aliases?: Record<string, string>; hidden: boolean };

/** Compare only the already-loaded inventory for the current account. No requests, no persistence. */
export function ServerLocationCard({ server, servers, aliases, hidden }: Props) {
  const { t } = useTranslation();
  const loc = readServerLocation(server);
  const peers = servers.filter(s => s.serviceName && s.serviceName !== server.serviceName);
  const friendlyName = (s: OwnedServer) => aliasOf(aliases, s.serviceName, s.name || s.serviceName);
  const label = (s: OwnedServer) => {
    if (hidden) return t(`${K}.serverNumber`, { n: servers.indexOf(s) + 1 });
    const friendly = friendlyName(s);
    return friendly !== s.serviceName && servers.some(p => p.serviceName !== s.serviceName && friendlyName(p) === friendly)
      ? `${friendly} · ${s.serviceName}` : friendly;
  };
  const rackText = (rack?: string) => !rack ? t(`${K}.unknown`) : hidden ? t(`${K}.hidden`) : rack;

  return (
    <div className="border border-border rounded-xl px-3 sm:px-3.5 py-3 min-w-0">
      <div className="flex items-center gap-2 text-[11px] text-muted-foreground">
        <MapPin className="w-3.5 h-3.5 shrink-0" aria-hidden />{t("maint.overview.info.dc")}
      </div>
      <div className="mt-0.5 text-[13px] font-semibold leading-snug break-words">{loc.dc ?? t(`${K}.unknown`)}</div>
      <div className="mt-1 text-[12px] text-muted-foreground [overflow-wrap:anywhere]">{t(`${K}.rack`)} · <span className="font-mono text-foreground">{rackText(loc.rack)}</span></div>
      {peers.length > 0 && (
        <Dialog>
          <DialogTrigger asChild>
            <button type="button" className="mt-1 inline-flex min-h-8 items-center gap-1.5 rounded text-left text-xs font-medium text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
              <ArrowLeftRight className="w-3.5 h-3.5 shrink-0" aria-hidden />{t(`${K}.compare`)}
            </button>
          </DialogTrigger>
          <DialogContent className="min-w-0">
            <DialogHeader className="pr-7">
              <DialogTitle>{t(`${K}.title`)}</DialogTitle>
              <DialogDescription>{t(`${K}.description`)}</DialogDescription>
            </DialogHeader>
            <LocationComparison current={server} peers={peers} label={label} rackText={rackText} />
          </DialogContent>
        </Dialog>
      )}
    </div>
  );
}

function LocationComparison({ current, peers, label, rackText }: {
  current: OwnedServer; peers: OwnedServer[]; label: (s: OwnedServer) => string; rackText: (s?: string) => string;
}) {
  const { t } = useTranslation();
  // Pin the chosen identity, not its index: a list refresh can reorder or remove rows.
  const [peerName, setPeerName] = useState(() => peers.length === 1 ? peers[0].serviceName : "");
  const peerIndex = peers.findIndex(s => s.serviceName === peerName);
  const peer = peers[peerIndex];
  const verdict = peer && compareServerLocations(readServerLocation(current), readServerLocation(peer));
  const note = verdict === "dcUnknown" ? "missingDc" : verdict === "differentDc" ? "distinctCodes" : "sharedSite";
  const details = (s: OwnedServer, role: "current" | "other") => {
    const loc = readServerLocation(s);
    return (
      <div className="min-w-0 rounded-xl border border-border px-3 py-2.5">
        <div className="text-xs text-muted-foreground">{t(`${K}.${role}`)}</div>
        <div className="mt-0.5 font-medium text-sm [overflow-wrap:anywhere]">{label(s)}</div>
        <dl className="mt-2 space-y-1 text-xs">
          <div><dt className="inline text-muted-foreground">{t("maint.overview.info.dc")} · </dt><dd className="inline font-mono [overflow-wrap:anywhere]">{loc.dc ?? t(`${K}.unknown`)}</dd></div>
          <div><dt className="inline text-muted-foreground">{t(`${K}.rack`)} · </dt><dd className="inline font-mono [overflow-wrap:anywhere]">{rackText(loc.rack)}</dd></div>
        </dl>
      </div>
    );
  };
  return (
    <div className="min-w-0 space-y-3">
      {(peers.length > 1 || !peer) && (
        <label className="block text-xs text-muted-foreground">
          {t(`${K}.other`)}
          <select className="mt-1 block w-full min-w-0 rounded-lg border border-input bg-background px-2.5 h-10 text-sm text-foreground"
            value={peerIndex < 0 ? "" : String(peerIndex)}
            onChange={e => setPeerName(peers[Number(e.currentTarget.value)]?.serviceName ?? "")}>
            <option value="" disabled>{t(`${K}.select`)}</option>
            {peers.map((s, idx) => <option key={s.serviceName} value={idx}>{label(s)}</option>)}
          </select>
        </label>
      )}
      <div className="grid min-w-0 gap-2 sm:grid-cols-2">
        {details(current, "current")}{peer && details(peer, "other")}
      </div>
      <div role="status" aria-live="polite">
        {verdict && <div className="rounded-xl bg-muted/60 px-3 py-2.5">
          <p className="font-semibold text-sm">{t(`${K}.${verdict}`)}</p>
          <p className="mt-1 text-xs leading-relaxed text-muted-foreground">{t(`${K}.${note}`)}</p>
        </div>}
      </div>
    </div>
  );
}
