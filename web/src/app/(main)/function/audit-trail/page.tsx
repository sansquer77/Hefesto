"use client";

import * as React from "react";

import { AlertCircleIcon, ChevronLeftIcon, ChevronRightIcon, Loader2Icon, RefreshCwIcon, ShieldCheckIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api } from "@/lib/api";
import type { AuditTrailIntegrity, AuditTrailRecord } from "@/lib/types";

const PAGE_SIZE = 50;

function fmtTime(value: string) {
  return new Date(value).toLocaleString();
}

function shortHash(value: string) {
  return `${value.slice(0, 12)}…`;
}

export default function AuditTrailPage() {
  const [enabled, setEnabled] = React.useState(false);
  const [degraded, setDegraded] = React.useState(false);
  const [writeFailures, setWriteFailures] = React.useState(0);
  const [storage, setStorage] = React.useState("");
  const [total, setTotal] = React.useState(0);
  const [events, setEvents] = React.useState<AuditTrailRecord[]>([]);
  const [cursor, setCursor] = React.useState<number | undefined>();
  const [history, setHistory] = React.useState<Array<number | undefined>>([]);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");
  const [integrity, setIntegrity] = React.useState<AuditTrailIntegrity | null>(null);
  const [verifying, setVerifying] = React.useState(false);
  const [selected, setSelected] = React.useState<AuditTrailRecord | null>(null);

  const load = React.useCallback(async () => {
    setLoading(true);
    try {
      const [status, page] = await Promise.all([
        api.auditTrailStatus(),
        api.auditTrailEvents({ beforeId: cursor, limit: PAGE_SIZE }),
      ]);
      setEnabled(status.enabled);
      setDegraded(status.degraded ?? false);
      setWriteFailures(status.write_failures ?? 0);
      setStorage(status.relative_path ?? status.storage ?? "");
      setEvents(page.events ?? []);
      setTotal(page.total ?? 0);
      setIntegrity(null);
      setError("");
    } catch (e) {
      setError((e as Error).message || "Could not load the independent audit trail.");
    } finally {
      setLoading(false);
    }
  }, [cursor]);

  React.useEffect(() => {
    void load();
  }, [load]);

  const verify = async () => {
    setVerifying(true);
    try {
      setIntegrity(await api.verifyAuditTrail());
      setError("");
    } catch (e) {
      setError((e as Error).message || "Could not verify the audit chain.");
    } finally {
      setVerifying(false);
    }
  };

  const goOlder = () => {
    if (events.length === 0) return;
    setHistory((previous) => [...previous, cursor]);
    setCursor(events[events.length - 1].id);
  };

  const goNewer = () => {
    if (history.length === 0) return;
    setCursor(history[history.length - 1]);
    setHistory((previous) => previous.slice(0, -1));
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <ShieldCheckIcon className="size-5 text-muted-foreground" />
          <h1 className="text-xl font-semibold tracking-tight">Independent audit trail</h1>
          <Badge variant={enabled ? "secondary" : "destructive"}>{enabled ? `${total} events` : "Unavailable"}</Badge>
        </div>
        <div className="flex gap-2">
          <Button variant="outline" size="sm" onClick={() => void load()} disabled={loading}>
            <RefreshCwIcon className={loading ? "animate-spin" : ""} />
            Refresh
          </Button>
          <Button variant="outline" size="sm" onClick={() => void verify()} disabled={!enabled || verifying}>
            {verifying ? <Loader2Icon className="animate-spin" /> : <ShieldCheckIcon />}
            Verify hash chain
          </Button>
        </div>
      </div>

      <Card>
        <CardContent className="space-y-2 py-4 text-sm">
          <p>
            Local append-only SQLite ledger{storage ? `: ${storage}` : ""}. It records tool requests and results for all
            agents except the Environment Auditor. Sensitive-looking values are redacted and each event is size-limited.
          </p>
          <p className="text-muted-foreground text-xs">
            This observes agent tool-call boundaries; it is not OS-level process or network monitoring. A privileged
            administrator of this same host can still alter the ledger. The chain detects in-place and interior changes,
            but not tail truncation without an external checkpoint; it is not a signature or tamper-proof anchor.
          </p>
          {degraded && (
            <p className="text-destructive text-xs" role="alert">
              The ledger has reported {writeFailures} write failure(s). Some actions may not have been recorded; inspect
              backend logs before relying on this trail.
            </p>
          )}
          {integrity && (
            <div className="flex flex-wrap items-center gap-2">
              <Badge variant={integrity.valid ? "secondary" : "destructive"}>
                {integrity.valid ? "Chain valid" : `Tampering detected at event ${integrity.first_bad_id}`}
              </Badge>
              <span className="text-muted-foreground text-xs">
                {integrity.events} verified · head {shortHash(integrity.head_hash)} · {fmtTime(integrity.verified_at)}
              </span>
            </div>
          )}
        </CardContent>
      </Card>

      {error && (
        <p className="text-destructive flex items-center gap-2 text-sm" role="alert">
          <AlertCircleIcon className="size-4 shrink-0" /> {error}
        </p>
      )}

      <div className="flex min-h-0 flex-1 flex-col">
        <Card className="flex min-h-0 flex-1 flex-col overflow-hidden py-0">
          <div className="min-h-0 flex-1 overflow-auto">
            <Table>
              <TableHeader className="sticky top-0 z-10 bg-card">
                <TableRow>
                  <TableHead>Recorded</TableHead>
                  <TableHead>Agent</TableHead>
                  <TableHead>Task / intent</TableHead>
                  <TableHead>Tool</TableHead>
                  <TableHead>Event</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Hash</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {loading && events.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={7} className="py-12 text-center">
                      <Loader2Icon className="mx-auto size-5 animate-spin text-muted-foreground" />
                    </TableCell>
                  </TableRow>
                ) : events.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={7} className="py-12 text-center text-muted-foreground">
                      {enabled ? "No agent tool calls recorded yet." : "The local audit ledger is unavailable."}
                    </TableCell>
                  </TableRow>
                ) : (
                  events.map((record) => (
                    <TableRow key={record.id} className="cursor-pointer" onClick={() => setSelected(record)}>
                      <TableCell className="whitespace-nowrap text-xs">{fmtTime(record.event.recorded_at)}</TableCell>
                      <TableCell className="font-mono text-xs">{record.event.agent_key || "unknown"}</TableCell>
                      <TableCell className="font-mono text-xs">
                        {record.event.task_id ? `T${record.event.task_id}` : record.event.session_id || "—"}
                        {record.event.intent_id ? ` / I${record.event.intent_id}` : ""}
                      </TableCell>
                      <TableCell className="font-mono text-xs">{record.event.tool}</TableCell>
                      <TableCell className="text-xs">{record.event.phase}</TableCell>
                      <TableCell>
                        <Badge variant={record.event.status === "failed" ? "destructive" : "outline"}>
                          {record.event.status}
                        </Badge>
                      </TableCell>
                      <TableCell className="font-mono text-xs">{shortHash(record.hash)}</TableCell>
                    </TableRow>
                  ))
                )}
              </TableBody>
            </Table>
          </div>
          <div className="flex items-center justify-between border-t px-3 py-2 text-xs text-muted-foreground">
            <span>{total} events · newest first</span>
            <div className="flex gap-1">
              <Button variant="outline" size="icon" className="size-8" disabled={history.length === 0 || loading} onClick={goNewer}>
                <ChevronLeftIcon />
              </Button>
              <Button
                variant="outline"
                size="icon"
                className="size-8"
                disabled={(history.length * PAGE_SIZE + events.length) >= total || events.length < PAGE_SIZE || loading}
                onClick={goOlder}
              >
                <ChevronRightIcon />
              </Button>
            </div>
          </div>
        </Card>
      </div>

      <Dialog open={selected !== null} onOpenChange={(open) => !open && setSelected(null)}>
        <DialogContent className="max-h-[85vh] overflow-auto sm:max-w-3xl">
          {selected && (
            <>
              <DialogHeader>
                <DialogTitle>Audit event #{selected.id}</DialogTitle>
                <DialogDescription>
                  {fmtTime(selected.event.recorded_at)} · {selected.event.agent_key} · {selected.event.tool} ·{" "}
                  {selected.event.phase} / {selected.event.status}
                </DialogDescription>
              </DialogHeader>
              <div className="space-y-3">
                <div>
                  <h3 className="mb-1 text-xs font-medium text-muted-foreground">Sanitized tool input</h3>
                  <pre className="max-h-56 overflow-auto rounded-md border bg-muted/30 p-3 font-mono text-xs whitespace-pre-wrap break-all">
                    {selected.event.input || "(empty)"}
                  </pre>
                </div>
                <div>
                  <h3 className="mb-1 text-xs font-medium text-muted-foreground">Sanitized tool result</h3>
                  <pre className="max-h-56 overflow-auto rounded-md border bg-muted/30 p-3 font-mono text-xs whitespace-pre-wrap break-all">
                    {selected.event.output || "(empty)"}
                  </pre>
                </div>
                {selected.event.redacted && <Badge variant="outline">Sensitive-looking content redacted</Badge>}
                {selected.event.truncated && <Badge variant="outline">Content truncated</Badge>}
                <div className="space-y-1 break-all font-mono text-[11px] text-muted-foreground">
                  <p>Previous hash: {selected.previous_hash}</p>
                  <p>Event hash: {selected.hash}</p>
                  <p>Tool-use ID: {selected.event.tool_use_id}</p>
                  {selected.event.exploration_id && <p>Exploration ID: {selected.event.exploration_id}</p>}
                </div>
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
