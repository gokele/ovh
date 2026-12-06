import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { errorMessage, LoadFailed } from "@/components/common/LoadFailed";
import { useRenewalOptions } from "@/hooks/use-server-control";

const scope = "maint.renewal.options";

export function RenewalOptions({ serviceName, disabled }: { serviceName: string; disabled: boolean }) {
  const { t } = useTranslation();
  const { options, enable } = useRenewalOptions(serviceName);
  const [selection, setSelected] = useState<string | null>(null);
  const selected = options.data?.some((option) => option.id === selection && option.canEnableAutoRenewal) ? selection : null;
  const busy = disabled || enable.isPending || options.isFetching;

  async function confirm(id: string) {
    try {
      const result = await enable.mutateAsync(id);
      setSelected(null);
      if (result.verified) toast.success(t(`${scope}.updated`));
      else toast.warning(t(`${scope}.unverified`));
    } catch (error) {
      setSelected(null);
      toast.error(errorMessage(error));
    }
  }

  return (
    <section className="space-y-2 border-t pt-3" aria-label={t(`${scope}.title`)}>
      <h3 className="text-sm font-semibold">{t(`${scope}.title`)}</h3>
      {options.isPending ? (
        <p className="text-xs text-muted-foreground">{t(`${scope}.loading`)}</p>
      ) : options.isError ? (
        <LoadFailed compact error={options.error} onRetry={() => void options.refetch()} />
      ) : options.data?.length ? (
        <ul className="divide-y rounded-xl border text-xs">
          {options.data.map((option) => {
            const label = option.description || option.name || `#${option.id}`;
            const mode = option.mode === "automatic" ? "auto" : option.mode === "manual" ? "manual" : "unknown";
            return (
              <li key={option.id} className="space-y-2 p-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="min-w-0 flex-1 break-words">
                    <p className="font-medium">{label}</p>
                    <p className={mode === "manual" ? "text-warning" : "text-muted-foreground"}>
                      {t(mode === "unknown" ? `${scope}.unknown` : `maint.renewal.mode.${mode}`)}
                    </p>
                  </div>
                  {option.canEnableAutoRenewal && selected !== option.id && (
                    <Button size="sm" variant="outline" disabled={busy || selected !== null} onClick={() => setSelected(option.id)}>
                      {t(`${scope}.enable`)}
                    </Button>
                  )}
                </div>
                {selected === option.id && (
                  <div className="space-y-2 rounded-lg bg-muted p-2">
                    <p>{t(`${scope}.confirm`, { name: label })}</p>
                    <div className="flex flex-wrap justify-end gap-2">
                      <Button size="sm" variant="outline" disabled={enable.isPending} onClick={() => setSelected(null)}>
                        {t("common.cancel")}
                      </Button>
                      <Button size="sm" disabled={busy || !option.canEnableAutoRenewal} onClick={() => void confirm(option.id)}>
                        {t(`${scope}.enable`)}
                      </Button>
                    </div>
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      ) : (
        <p className="text-xs text-muted-foreground">{t(`${scope}.empty`)}</p>
      )}
    </section>
  );
}
