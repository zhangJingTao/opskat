import { useState } from "react";
import { useTranslation } from "react-i18next";
import { ChevronDown, ChevronRight } from "lucide-react";
import { Button } from "@opskat/ui";
import type { ElasticsearchTabState } from "@/stores/elasticsearchStore";
import { EmptyState, LoadingBlock } from "./shared";

interface ILMViewProps {
  state: ElasticsearchTabState;
}

export function ElasticsearchILMView({ state }: ILMViewProps) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  if (state.loadingILM && state.ilmPolicies.length === 0) return <LoadingBlock />;
  if (state.ilmPolicies.length === 0) return <EmptyState text={t("query.empty")} />;
  return (
    <div className="p-4">
      <div className="overflow-x-auto rounded-md border bg-card">
        <table className="w-full text-sm">
          <thead className="bg-muted/40 text-xs uppercase text-muted-foreground">
            <tr>
              <th className="w-8 px-2 py-2" />
              <th className="px-3 py-2 text-left">{t("query.elasticsearchILMPolicyName")}</th>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchILMPolicyDefinition")}</th>
            </tr>
          </thead>
          <tbody>
            {state.ilmPolicies.map((p) => {
              const open = expanded.has(p.name);
              return (
                <>
                  <tr key={p.name} className="border-t">
                    <td className="px-2 py-1.5">
                      <Button
                        size="sm"
                        variant="ghost"
                        className="h-6 w-6 p-0"
                        onClick={() => {
                          const next = new Set(expanded);
                          if (open) next.delete(p.name);
                          else next.add(p.name);
                          setExpanded(next);
                        }}
                      >
                        {open ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
                      </Button>
                    </td>
                    <td className="px-3 py-1.5 font-mono text-xs">{p.name}</td>
                    <td className="px-3 py-1.5 text-xs text-muted-foreground">
                      {open ? "" : t("query.elasticsearchILMPolicyClickToExpand")}
                    </td>
                  </tr>
                  {open && (
                    <tr key={`${p.name}-body`} className="border-t bg-muted/20">
                      <td />
                      <td colSpan={2} className="px-3 py-2">
                        <pre className="overflow-x-auto rounded bg-background p-2 font-mono text-[11px] leading-relaxed">
                          {JSON.stringify(p.policy, null, 2)}
                        </pre>
                      </td>
                    </tr>
                  )}
                </>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}
