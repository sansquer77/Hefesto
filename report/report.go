// Package report renders a deliverable Markdown report from the exploration
// graph: confirmed findings (with severity/evidence) (docs §15 P5).
package report

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Autumn-27/artex/db"
)

// Input bundles what the report needs.
type Input struct {
	Title       string
	Goal        string
	GeneratedAt time.Time
	AssetCounts map[string]int
	Findings    []*db.Node
}

type findingView struct {
	VulnClass         string
	Name              string
	Severity          string
	Summary           string
	PoC               string
	CWEIDs            []string
	PrimaryCWE        string
	CWESource         string
	CWECatalogVersion string
	CWECatalogDate    string
	CWECatalogSHA256  string
}

func parseFinding(n *db.Node) findingView {
	var p struct {
		VulnClass         string   `json:"vulnclass"`
		Name              string   `json:"name"`
		Severity          string   `json:"severity"`
		Summary           string   `json:"summary"`
		CWEIDs            []string `json:"cwe_ids"`
		PrimaryCWE        string   `json:"primary_cwe"`
		CWESource         string   `json:"cwe_source"`
		CWECatalogVersion string   `json:"cwe_catalog_version"`
		CWECatalogDate    string   `json:"cwe_catalog_date"`
		CWECatalogSHA256  string   `json:"cwe_catalog_sha256"`
		Evidence          struct {
			PoC string `json:"poc"`
		} `json:"evidence"`
	}
	_ = json.Unmarshal(n.Payload, &p)
	return findingView{
		VulnClass: p.VulnClass, Name: p.Name, Severity: p.Severity, Summary: p.Summary, PoC: p.Evidence.PoC,
		CWEIDs: p.CWEIDs, PrimaryCWE: p.PrimaryCWE, CWESource: p.CWESource,
		CWECatalogVersion: p.CWECatalogVersion, CWECatalogDate: p.CWECatalogDate, CWECatalogSHA256: p.CWECatalogSHA256,
	}
}

func findingViewCWELine(f findingView) string {
	if len(f.CWEIDs) == 0 && f.PrimaryCWE == "" {
		return ""
	}
	codes := make([]string, 0, len(f.CWEIDs))
	for _, code := range f.CWEIDs {
		if code == f.PrimaryCWE {
			codes = append(codes, code+" (primary)")
		} else {
			codes = append(codes, code)
		}
	}
	var meta []string
	if f.CWESource != "" {
		meta = append(meta, "source: "+f.CWESource)
	}
	if f.CWECatalogVersion != "" {
		v := f.CWECatalogVersion
		if f.CWECatalogDate != "" {
			v += " (" + f.CWECatalogDate + ")"
		}
		meta = append(meta, "catalog: "+v)
	}
	if f.CWECatalogSHA256 != "" {
		meta = append(meta, "catalog sha256: "+f.CWECatalogSHA256)
	}
	line := "- **CWE**: " + strings.Join(codes, ", ")
	if len(meta) > 0 {
		line += " — " + strings.Join(meta, "; ")
	}
	return line
}

var sevRank = map[string]int{"critical": 0, "high": 1, "medium": 2, "low": 3, "": 4}

// Markdown renders the report.
func Markdown(in Input) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Hefesto · Penetration Test Report — %s\n\n", nz(in.Title, "Unnamed task"))
	fmt.Fprintf(&b, "- **Task goal**: %s\n", nz(in.Goal, "(unspecified)"))
	fmt.Fprintf(&b, "- **Generated at**: %s\n\n", in.GeneratedAt.Format("2006-01-02 15:04:05"))

	// summary
	fmt.Fprintf(&b, "## Summary\n\n")
	fmt.Fprintf(&b, "- Confirmed findings: **%d**\n", len(in.Findings))
	fmt.Fprintf(&b, "- Assets: ")
	var types []string
	for t := range in.AssetCounts {
		types = append(types, t)
	}
	sort.Strings(types)
	for i, t := range types {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s %d", t, in.AssetCounts[t])
	}
	b.WriteString("\n\n")

	// findings
	fmt.Fprintf(&b, "## Findings\n\n")
	if len(in.Findings) == 0 {
		b.WriteString("_No vulnerabilities confirmed this time._\n\n")
	} else {
		fs := make([]findingView, 0, len(in.Findings))
		for _, n := range in.Findings {
			fs = append(fs, parseFinding(n))
		}
		sort.SliceStable(fs, func(i, j int) bool { return sevRank[fs[i].Severity] < sevRank[fs[j].Severity] })
		for i, f := range fs {
			fmt.Fprintf(&b, "### %d. [%s] %s\n\n", i+1, strings.ToUpper(nz(f.Severity, "info")), nz(f.Name, nz(f.VulnClass, "Uncategorized")))
			if line := findingViewCWELine(f); line != "" {
				fmt.Fprintf(&b, "%s\n\n", line)
			}
			fmt.Fprintf(&b, "%s\n\n", nz(f.Summary, ""))
			if f.PoC != "" {
				fmt.Fprintf(&b, "**PoC / Evidence:**\n\n```\n%s\n```\n\n", f.PoC)
			}
		}
	}

	return b.String()
}

func nz(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}
