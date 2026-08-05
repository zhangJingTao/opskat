import { useState } from "react";
import { useTranslation } from "react-i18next";
import { ChevronDown, ChevronRight } from "lucide-react";
import { Button } from "@opskat/ui";
import type { ElasticsearchTabState } from "@/stores/elasticsearchStore";
import { EmptyState, LoadingBlock } from "./shared";

interface TemplatesViewProps {
  state: ElasticsearchTabState;
}

export function ElasticsearchTemplatesView({ state }: TemplatesViewProps) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  if (state.loadingTemplates && state.templates.length === 0) return <LoadingBlock />;
  if (state.templates.length === 0) return <EmptyState text={t("query.empty")} />;
  return (
    <div className="p-4">
      <div className="overflow-x-auto rounded-md border bg-card">
        <table className="w-full text-sm">
          <thead className="bg-muted/40 text-xs uppercase text-muted-foreground">
            <tr>
              <th className="w-8 px-2 py-2" />
              <th className="px-3 py-2 text-left">{t("query.elasticsearchTemplateName")}</th>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchTemplatePatterns")}</th>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchTemplateComposedOf")}</th>
              <th className="px-3 py-2 text-right">{t("query.elasticsearchTemplatePriority")}</th>
              <th className="px-3 py-2 text-right">{t("query.elasticsearchTemplateVersion")}</th>
            </tr>
          </thead>
          <tbody>
            {state.templates.map((tpl) => {
              const open = expanded.has(tpl.name);
              return (
                <tr key={tpl.name} className="border-t">
                  <td className="px-2 py-1.5">
                    <Button
                      size="sm"
                      variant="ghost"
                      className="h-6 w-6 p-0"
                      onClick={() => {
                        const next = new Set(expanded);
                        if (open) next.delete(tpl.name);
                        else next.add(tpl.name);
                        setExpanded(next);
                      }}
                    >
                      {open ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
                    </Button>
                  </td>
                  <td className="px-3 py-1.5 font-mono text-xs">{tpl.name}</td>
                  <td className="max-w-[280px] truncate px-3 py-1.5 font-mono text-xs">
                    {(tpl.indexPatterns || []).join(", ") || "—"}
                  </td>
                  <td className="max-w-[240px] truncate px-3 py-1.5 font-mono text-xs">
                    {(tpl.composedOf || []).join(", ") || "—"}
                  </td>
                  <td className="px-3 py-1.5 text-right tabular-nums">{tpl.priority ?? "—"}</td>
                  <td className="px-3 py-1.5 text-right tabular-nums">{tpl.version ?? "—"}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}
