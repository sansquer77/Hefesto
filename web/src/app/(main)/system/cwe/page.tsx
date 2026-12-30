"use client";

import * as React from "react";

import { BookOpen, Database, History, RefreshCw, Search, Upload } from "lucide-react";
import { toast } from "sonner";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Spinner } from "@/components/ui/spinner";
import { Switch } from "@/components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api } from "@/lib/api";
import type { CWECatalogEntry, CWECatalogVersion, CWEUpdateConfig } from "@/lib/types";

const DEFAULT_UPDATE_URL = "https://cwe.mitre.org/data/xml/cwec_latest.xml.zip";

function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const data = typeof reader.result === "string" ? reader.result : "";
      const comma = data.indexOf(",");
      resolve(comma >= 0 ? data.slice(comma + 1) : data);
    };
    reader.onerror = () => reject(reader.error ?? new Error("Failed to read file"));
    reader.readAsDataURL(file);
  });
}

function fmtDateTime(value?: string) {
  if (!value) return "Never";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return d.toLocaleString();
}

function cweResultLabel(value?: string) {
  switch (value) {
    case "updated":
      return "Updated";
    case "up_to_date":
      return "Up to date";
    case "error":
      return "Error";
    default:
      return value || "—";
  }
}

export default function CWECatalogPage() {
  const [active, setActive] = React.useState<CWECatalogVersion | null>(null);
  const [versions, setVersions] = React.useState<CWECatalogVersion[]>([]);
  const [updateConfig, setUpdateConfig] = React.useState<CWEUpdateConfig | null>(null);
  const [loadingCatalog, setLoadingCatalog] = React.useState(true);

  const [query, setQuery] = React.useState("");
  const [submittedQuery, setSubmittedQuery] = React.useState("");
  const [entries, setEntries] = React.useState<CWECatalogEntry[]>([]);
  const [searching, setSearching] = React.useState(false);

  const [file, setFile] = React.useState<File | null>(null);
  const [importActivate, setImportActivate] = React.useState(true);
  const [importing, setImporting] = React.useState(false);
  const fileInputRef = React.useRef<HTMLInputElement>(null);

  const [activatingId, setActivatingId] = React.useState<number | null>(null);

  const [enabled, setEnabled] = React.useState(false);
  const [cadence, setCadence] = React.useState<"monthly" | "weekly">("monthly");
  const [updateURL, setUpdateURL] = React.useState(DEFAULT_UPDATE_URL);
  const [expectedSha, setExpectedSha] = React.useState("");
  const [savingUpdate, setSavingUpdate] = React.useState(false);
  const [checkingUpdate, setCheckingUpdate] = React.useState(false);

  const applyUpdateConfig = React.useCallback((cfg: CWEUpdateConfig | null) => {
    setUpdateConfig(cfg);
    if (!cfg) return;
    setEnabled(!!cfg.cwe_update_enabled);
    setCadence(cfg.cwe_update_cadence === "weekly" ? "weekly" : "monthly");
    setUpdateURL(cfg.cwe_update_url || DEFAULT_UPDATE_URL);
    setExpectedSha(cfg.cwe_update_expected_sha256 ?? "");
  }, []);

  const loadCatalog = React.useCallback(async () => {
    try {
      const res = await api.cweCatalog();
      setActive(res.active ?? null);
      setVersions(res.versions ?? []);
      applyUpdateConfig(res.update ?? null);
    } catch (e) {
      toast.error("Failed to load CWE catalog: " + (e as Error).message);
    } finally {
      setLoadingCatalog(false);
    }
  }, [applyUpdateConfig]);

  const loadEntries = React.useCallback(async (q: string) => {
    setSearching(true);
    try {
      const res = await api.cweSearch(q, 100);
      setEntries(res.entries ?? []);
    } catch (e) {
      toast.error("CWE search failed: " + (e as Error).message);
    } finally {
      setSearching(false);
    }
  }, []);

  React.useEffect(() => {
    void loadCatalog();
  }, [loadCatalog]);

  React.useEffect(() => {
    void loadEntries(submittedQuery);
  }, [submittedQuery, loadEntries, active?.id]);

  const submitSearch = (event: React.FormEvent) => {
    event.preventDefault();
    setSubmittedQuery(query.trim());
  };

  const importCatalog = async () => {
    if (!file) {
      toast.error("Choose a CWE XML or ZIP catalog file first");
      return;
    }
    setImporting(true);
    try {
      const contentBase64 = await fileToBase64(file);
      const res = await api.cweImport({
        file_name: file.name,
        content_base64: contentBase64,
        activate: importActivate,
      });
      toast.success(`Imported CWE catalog ${res.version.version}${importActivate ? " and activated it" : ""}`);
      setFile(null);
      if (fileInputRef.current) fileInputRef.current.value = "";
      await loadCatalog();
      await loadEntries(submittedQuery);
    } catch (e) {
      toast.error("Import failed: " + (e as Error).message);
    } finally {
      setImporting(false);
    }
  };

  const activateVersion = async (id: number) => {
    setActivatingId(id);
    try {
      const res = await api.cweActivate(id);
      toast.success(`Activated CWE catalog ${res.version.version}`);
      await loadCatalog();
      await loadEntries(submittedQuery);
    } catch (e) {
      toast.error("Activation failed: " + (e as Error).message);
    } finally {
      setActivatingId(null);
    }
  };

  const saveUpdateConfig = async () => {
    setSavingUpdate(true);
    try {
      await api.setSettings({
        cwe_update_enabled: enabled,
        cwe_update_cadence: cadence,
        cwe_update_url: updateURL.trim(),
        cwe_update_expected_sha256: expectedSha.trim(),
      });
      toast.success("Saved CWE update configuration");
      await loadCatalog();
    } catch (e) {
      toast.error("Save failed: " + (e as Error).message);
    } finally {
      setSavingUpdate(false);
    }
  };

  const checkUpdateNow = async () => {
    setCheckingUpdate(true);
    try {
      const res = await api.cweUpdateCheck();
      if (res.ok) {
        toast.success(
          res.updated ? `CWE catalog updated to ${res.version}` : `CWE catalog is up to date (${res.version})`,
        );
      } else {
        toast.error("CWE update failed: " + (res.error || "unknown error"));
      }
      await loadCatalog();
      await loadEntries(submittedQuery);
    } catch (e) {
      toast.error("CWE update failed: " + (e as Error).message);
    } finally {
      setCheckingUpdate(false);
    }
  };

  return (
    <div className="flex flex-1 flex-col gap-4 md:gap-6">
      <div>
        <h1 className="flex items-center gap-2 text-xl font-semibold tracking-tight">
          <BookOpen className="size-5" />
          CWE Catalog
        </h1>
        <p className="text-muted-foreground text-sm">
          Local, versioned CWE reference catalog used to validate and trace structured finding classifications.
        </p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base">
            <Database className="size-4" />
            Active catalog
          </CardTitle>
          <CardDescription>
            Findings validate CWE assignments against this immutable snapshot. Older imported versions stay available for
            rollback below.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {loadingCatalog ? (
            <div className="flex min-h-24 items-center justify-center">
              <Spinner />
            </div>
          ) : active ? (
            <div className="grid gap-3 text-sm sm:grid-cols-2 lg:grid-cols-3">
              <div>
                <div className="text-muted-foreground text-xs">Version</div>
                <div className="font-medium">{active.version}</div>
              </div>
              <div>
                <div className="text-muted-foreground text-xs">Release date</div>
                <div>{active.release_date || "—"}</div>
              </div>
              <div>
                <div className="text-muted-foreground text-xs">Entries</div>
                <div>{active.entry_count}</div>
              </div>
              <div>
                <div className="text-muted-foreground text-xs">Source</div>
                <div>{active.source_name || "—"}</div>
              </div>
              <div>
                <div className="text-muted-foreground text-xs">Imported</div>
                <div>{fmtDateTime(active.imported_at)}</div>
              </div>
              <div>
                <div className="text-muted-foreground text-xs">Activated</div>
                <div>{fmtDateTime(active.activated_at)}</div>
              </div>
              <div className="sm:col-span-2 lg:col-span-3">
                <div className="text-muted-foreground text-xs">SHA-256</div>
                <code className="font-mono text-xs break-all">{active.sha256}</code>
              </div>
            </div>
          ) : (
            <Alert>
              <AlertTitle>No active CWE catalog</AlertTitle>
              <AlertDescription>
                Import a MITRE CWE XML or ZIP catalog below. Until a catalog is active, findings remain unclassified; agent
                CWE proposals are discarded for manual review.
              </AlertDescription>
            </Alert>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base">
            <Search className="size-4" />
            Browse weaknesses
          </CardTitle>
          <CardDescription>
            Search the active catalog by CWE ID, name, or description keywords. Agents can also shortlist entries via the
            local <code>search_cwe_catalog</code> tool.
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          <form className="flex flex-wrap gap-2" onSubmit={submitSearch}>
            <Input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search CWE ID, name, or keywords (e.g. CWE-79, injection)"
              aria-label="Search CWE catalog"
              className="min-w-[16rem] flex-1"
            />
            <Button type="submit" disabled={searching || !active}>
              {searching ? <Spinner data-icon="inline-start" /> : <Search data-icon="inline-start" />}
              Search
            </Button>
          </form>

          {!active ? (
            <p className="text-muted-foreground text-sm">Import and activate a catalog to browse entries.</p>
          ) : searching && entries.length === 0 ? (
            <div className="flex min-h-24 items-center justify-center">
              <Spinner />
            </div>
          ) : entries.length === 0 ? (
            <p className="text-muted-foreground text-sm">No matching CWE entries.</p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-28">CWE ID</TableHead>
                  <TableHead className="w-56">Name</TableHead>
                  <TableHead>Description</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {entries.map((entry) => (
                  <TableRow key={entry.cwe_id}>
                    <TableCell className="align-top font-mono text-xs">{entry.cwe_id}</TableCell>
                    <TableCell className="align-top">
                      <div className="flex flex-wrap items-center gap-1">
                        <span className="font-medium">{entry.name}</span>
                        {entry.abstraction && <Badge variant="outline">{entry.abstraction}</Badge>}
                      </div>
                      {entry.status && <div className="text-muted-foreground text-xs">Status: {entry.status}</div>}
                    </TableCell>
                    <TableCell className="align-top whitespace-normal">
                      <p className="text-sm leading-relaxed">{entry.description || "—"}</p>
                      {entry.related_weaknesses && entry.related_weaknesses.length > 0 && (
                        <p className="text-muted-foreground mt-1 text-xs">
                          Related: {entry.related_weaknesses.join(", ")}
                        </p>
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
          {active && entries.length > 0 && (
            <p className="text-muted-foreground text-xs">
              Showing {entries.length} entries from catalog {active.version}.
            </p>
          )}
        </CardContent>
      </Card>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base">
              <Upload className="size-4" />
              Offline import
            </CardTitle>
            <CardDescription>
              Import a MITRE CWE catalog XML or ZIP (up to 64 MiB). The server validates the catalog structure, computes the
              SHA-256, stores an immutable snapshot, and can activate it atomically.
            </CardDescription>
          </CardHeader>
          <CardContent className="flex flex-col gap-4">
            <div className="flex flex-col gap-2">
              <Label htmlFor="cwe-catalog-file">Catalog file</Label>
              <Input
                id="cwe-catalog-file"
                ref={fileInputRef}
                type="file"
                accept=".xml,.zip,application/xml,application/zip"
                disabled={importing}
                onChange={(e) => setFile(e.target.files?.[0] ?? null)}
              />
              <p className="text-muted-foreground text-xs">
                {file ? `Selected: ${file.name} (${Math.max(1, Math.round(file.size / 1024))} KiB)` : "No file selected."}
              </p>
            </div>
            <div className="flex items-center justify-between gap-4">
              <Label htmlFor="cwe-import-activate" className="text-sm font-normal text-muted-foreground">
                Activate after import{importActivate ? " · On" : " · Off"}
              </Label>
              <Switch
                id="cwe-import-activate"
                checked={importActivate}
                disabled={importing}
                onCheckedChange={setImportActivate}
              />
            </div>
            <div>
              <Button type="button" onClick={() => void importCatalog()} disabled={importing || !file}>
                {importing ? <Spinner data-icon="inline-start" /> : <Upload data-icon="inline-start" />}
                {importing ? "Importing…" : "Import catalog"}
              </Button>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base">
              <RefreshCw className="size-4" />
              Scheduled updates
            </CardTitle>
            <CardDescription>
              Optional HTTPS refresh of the catalog, disabled by default. The updater verifies the optional SHA-256, rejects
              downgrades or same-version hash mismatches, and activates a newer catalog atomically. Check now works even
              when the schedule is off.
            </CardDescription>
          </CardHeader>
          <CardContent className="flex flex-col gap-4">
            <div className="flex items-center justify-between gap-4">
              <Label htmlFor="cwe-update-enabled" className="text-sm font-normal text-muted-foreground">
                Enable scheduled updates{enabled ? " · On" : " · Off"}
              </Label>
              <Switch id="cwe-update-enabled" checked={enabled} onCheckedChange={setEnabled} disabled={savingUpdate} />
            </div>

            <div className="flex flex-col gap-2">
              <Label htmlFor="cwe-update-cadence">Cadence</Label>
              <Select value={cadence} onValueChange={(v) => setCadence(v as "monthly" | "weekly")}>
                <SelectTrigger id="cwe-update-cadence" className="w-full sm:w-48">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="monthly">Monthly (default)</SelectItem>
                  <SelectItem value="weekly">Weekly</SelectItem>
                </SelectContent>
              </Select>
            </div>

            <div className="flex flex-col gap-2">
              <Label htmlFor="cwe-update-url">Source URL</Label>
              <Input
                id="cwe-update-url"
                value={updateURL}
                onChange={(e) => setUpdateURL(e.target.value)}
                placeholder={DEFAULT_UPDATE_URL}
                autoComplete="off"
              />
              <p className="text-muted-foreground text-xs">HTTPS only; redirects must stay on HTTPS.</p>
            </div>

            <div className="flex flex-col gap-2">
              <Label htmlFor="cwe-update-sha">Expected SHA-256 (optional)</Label>
              <Input
                id="cwe-update-sha"
                value={expectedSha}
                onChange={(e) => setExpectedSha(e.target.value)}
                placeholder="64-character hex SHA-256"
                autoComplete="off"
                className="font-mono text-xs"
              />
            </div>

            <div className="flex flex-wrap gap-2">
              <Button type="button" onClick={() => void saveUpdateConfig()} disabled={savingUpdate}>
                {savingUpdate ? "Saving…" : "Save configuration"}
              </Button>
              <Button
                type="button"
                variant="outline"
                onClick={() => void checkUpdateNow()}
                disabled={checkingUpdate || savingUpdate}
              >
                {checkingUpdate ? <Spinner data-icon="inline-start" /> : <RefreshCw data-icon="inline-start" />}
                {checkingUpdate ? "Checking…" : "Check now"}
              </Button>
            </div>

            <div className="rounded-md border bg-muted/30 p-3 text-xs">
              <div className="mb-2 flex items-center gap-2 text-sm font-medium">
                <History className="size-4" />
                Update status
              </div>
              <dl className="grid gap-1.5 sm:grid-cols-2">
                <div>
                  <dt className="text-muted-foreground">Last check</dt>
                  <dd>{fmtDateTime(updateConfig?.cwe_update_last_check_at)}</dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">Last success</dt>
                  <dd>{fmtDateTime(updateConfig?.cwe_update_last_success_at)}</dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">Last result</dt>
                  <dd>{cweResultLabel(updateConfig?.cwe_update_last_result)}</dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">Last version</dt>
                  <dd>{updateConfig?.cwe_update_last_version || "—"}</dd>
                </div>
                {updateConfig?.cwe_update_last_error && (
                  <div className="sm:col-span-2">
                    <dt className="text-muted-foreground">Last error</dt>
                    <dd className="break-words text-destructive">{updateConfig.cwe_update_last_error}</dd>
                  </div>
                )}
              </dl>
            </div>
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base">
            <History className="size-4" />
            Imported versions
          </CardTitle>
          <CardDescription>
            Activate an older version to roll back. Existing finding CWE assignments keep the catalog version recorded when
            they were set.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {loadingCatalog ? (
            <div className="flex min-h-24 items-center justify-center">
              <Spinner />
            </div>
          ) : versions.length === 0 ? (
            <p className="text-muted-foreground text-sm">No catalog versions imported yet.</p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Version</TableHead>
                  <TableHead>Release date</TableHead>
                  <TableHead>Entries</TableHead>
                  <TableHead>Imported</TableHead>
                  <TableHead>SHA-256</TableHead>
                  <TableHead className="w-28">Action</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {versions.map((version) => (
                  <TableRow key={version.id}>
                    <TableCell>
                      <div className="flex items-center gap-2">
                        <span className="font-medium">{version.version}</span>
                        {version.is_active && <Badge>Active</Badge>}
                      </div>
                      {version.source_name && (
                        <div className="text-muted-foreground text-xs">{version.source_name}</div>
                      )}
                    </TableCell>
                    <TableCell>{version.release_date || "—"}</TableCell>
                    <TableCell>{version.entry_count}</TableCell>
                    <TableCell className="text-xs">{fmtDateTime(version.imported_at)}</TableCell>
                    <TableCell>
                      <code className="font-mono text-xs" title={version.sha256}>
                        {version.sha256.slice(0, 12)}…{version.sha256.slice(-8)}
                      </code>
                    </TableCell>
                    <TableCell>
                      {version.is_active ? (
                        <Badge variant="outline">Current</Badge>
                      ) : (
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={activatingId !== null}
                          onClick={() => void activateVersion(version.id)}
                        >
                          {activatingId === version.id ? "Activating…" : active && version.id < active.id ? "Roll back" : "Activate"}
                        </Button>
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
