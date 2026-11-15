"use client";

import * as React from "react";
import Link from "next/link";
import { AlertCircleIcon, BotIcon, RefreshCwIcon } from "lucide-react";

import { Markdown } from "@/components/markdown";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { api } from "@/lib/api";
import type { EnvironmentKillChainReport } from "@/lib/types";

export function KillChainReportPanel() {
  const [snapshot, setSnapshot] = React.useState<EnvironmentKillChainReport | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");

  const load = React.useCallback(async () => {
    setLoading(true);
    try {
      setSnapshot(await api.environmentKillChainReport());
      setError("");
    } catch (e) {
      setError((e as Error).message || "Could not load the saved report.");
    } finally {
      setLoading(false);
    }
  }, []);

  React.useEffect(() => {
    void load();
  }, [load]);

  const stale = snapshot?.report && (
    (snapshot.current_finding_count != null && snapshot.finding_count !== snapshot.current_finding_count) ||
    (snapshot.source_updated_at && snapshot.current_source_updated_at &&
      Date.parse(snapshot.source_updated_at) !== Date.parse(snapshot.current_source_updated_at))
  );

  return (
    <Card>
      <CardHeader className="gap-2 sm:flex-row sm:items-start sm:justify-between">
        <div className="space-y-1">
          <CardTitle className="text-base">Environment Kill Chain report</CardTitle>
          <CardDescription>
            Cross-task view of recorded findings and evidence. Original task severity and status are not changed.
          </CardDescription>
        </div>
        <div className="flex shrink-0 flex-wrap gap-2">
          <Button variant="outline" size="sm" onClick={() => void load()} disabled={loading}>
            <RefreshCwIcon className={loading ? "animate-spin" : ""} />
            Refresh
          </Button>
          <Button asChild size="sm">
            <Link href="/chat?agent=auditor">
              <BotIcon /> Open Auditor in Chat
            </Link>
          </Button>
        </div>
      </CardHeader>
      <CardContent className="space-y-3">
        <p className="text-muted-foreground text-xs">
          Running the Auditor sends finding summaries and bounded evidence excerpts to the LLM profile selected for that chat.
          Use a local model profile if this information must not leave the environment.
        </p>
        {error && (
          <p className="text-destructive flex items-center gap-2 text-sm" role="alert">
            <AlertCircleIcon className="size-4 shrink-0" /> {error}
          </p>
        )}
        {loading && !snapshot ? (
          <p className="text-muted-foreground text-sm">Loading saved report…</p>
        ) : snapshot?.report ? (
          <>
            <div className="text-muted-foreground flex flex-wrap items-center gap-2 text-xs">
              <span>{snapshot.finding_count} findings included</span>
              {snapshot.updated_at && <span>· Updated {new Date(snapshot.updated_at).toLocaleString()}</span>}
              {stale && <Badge variant="destructive">Findings changed — regenerate</Badge>}
            </div>
            <div className="max-h-[36rem] overflow-auto rounded-md border p-4">
              <Markdown text={snapshot.report} />
            </div>
          </>
        ) : (
          <p className="text-muted-foreground text-sm">
            {error ? "The saved report could not be loaded." : "No environment-wide report has been generated yet. Open the Auditor in Chat and request a current consolidation."}
          </p>
        )}
      </CardContent>
    </Card>
  );
}
