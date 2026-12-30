package db

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"
)

const sampleCWECatalogXML = `<?xml version="1.0" encoding="UTF-8"?>
<Weakness_Catalog Name="MITRE CWE" Version="4.19" Date="2026-01-15">
  <Weaknesses>
    <Weakness ID="79" Name="Cross-site Scripting" Abstraction="Base" Status="Stable">
      <Description>Improper neutralization of input during web page generation.</Description>
      <Related_Weaknesses>
        <Related_Weakness CWE_ID="80"/>
        <Related_Weakness CWE_ID="79"/>
      </Related_Weaknesses>
    </Weakness>
    <Weakness ID="89" Name="SQL Injection" Abstraction="Base" Status="Stable">
      <Description><xhtml:p>Improper neutralization of SQL syntax.</xhtml:p></Description>
    </Weakness>
    <Weakness ID="200" Name="Exposure" Abstraction="Class" Status="Incomplete">
      <Extended_Description>Fallback extended description.</Extended_Description>
    </Weakness>
  </Weaknesses>
</Weakness_Catalog>`

func TestNormalizeCWEAndList(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"79", "CWE-79"}, {"079", "CWE-79"}, {"cwe-79", "CWE-79"}, {"CWE 79", "CWE-79"}, {"CWE79", "CWE-79"},
	} {
		got, err := NormalizeCWE(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("NormalizeCWE(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "CWE-", "CWE-abc", "0", "CWE-0", "-5"} {
		if _, err := NormalizeCWE(bad); !errors.Is(err, ErrInvalidCWE) {
			t.Fatalf("NormalizeCWE(%q) err = %v, want ErrInvalidCWE", bad, err)
		}
	}
	list, err := NormalizeCWEList([]string{"79", "cwe-079", " CWE-89 "})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(list, ",") != "CWE-79,CWE-89" {
		t.Fatalf("list = %v", list)
	}
	if primary, err := NormalizePrimaryCWE(list, "89"); err != nil || primary != "CWE-89" {
		t.Fatalf("primary = %q, %v", primary, err)
	}
	if _, err := NormalizePrimaryCWE(list, "200"); err == nil {
		t.Fatal("primary not in list should fail")
	}
}

func TestParseCWECatalogXMLAndZip(t *testing.T) {
	parsed, err := ParseCWECatalog([]byte(sampleCWECatalogXML), "cwec.xml")
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Version != "4.19" || parsed.ReleaseDate != "2026-01-15" || parsed.SourceName != "MITRE CWE" || len(parsed.Entries) != 3 {
		t.Fatalf("parsed = %+v", parsed)
	}
	byID := map[string]CWECatalogEntry{}
	for _, e := range parsed.Entries {
		byID[e.CWEID] = e
	}
	if byID["CWE-79"].Name != "Cross-site Scripting" || len(byID["CWE-79"].RelatedWeaknesses) != 1 || byID["CWE-79"].RelatedWeaknesses[0] != "CWE-80" {
		t.Fatalf("CWE-79 = %+v", byID["CWE-79"])
	}
	if byID["CWE-89"].Description != "Improper neutralization of SQL syntax." {
		t.Fatalf("nested description = %q", byID["CWE-89"].Description)
	}
	if byID["CWE-200"].Description != "Fallback extended description." {
		t.Fatalf("extended fallback = %q", byID["CWE-200"].Description)
	}

	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	w, err := zw.Create("cwec_latest.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(sampleCWECatalogXML)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	fromZip, err := ParseCWECatalog(zbuf.Bytes(), "cwec_latest.xml.zip")
	if err != nil {
		t.Fatal(err)
	}
	if fromZip.Version != parsed.Version || len(fromZip.Entries) != len(parsed.Entries) {
		t.Fatalf("zip parse mismatch: %+v", fromZip)
	}
}

func TestParseCWECatalogRejectsInvalid(t *testing.T) {
	for _, data := range [][]byte{
		nil,
		[]byte("<NotACatalog/>"),
		[]byte(`<Weakness_Catalog Version="1.0"><Weaknesses></Weaknesses></Weakness_Catalog>`),
		[]byte(`<Weakness_Catalog Version=""><Weaknesses><Weakness ID="79" Name="x"/></Weaknesses></Weakness_Catalog>`),
	} {
		if _, err := ParseCWECatalog(data, "bad.xml"); !errors.Is(err, ErrCWECatalogParseFailed) {
			t.Fatalf("ParseCWECatalog(%q) err = %v, want parse failure", data, err)
		}
	}
	dup := `<Weakness_Catalog Version="1.0"><Weaknesses><Weakness ID="79" Name="a"/><Weakness ID="079" Name="b"/></Weaknesses></Weakness_Catalog>`
	if _, err := ParseCWECatalog([]byte(dup), "dup.xml"); !errors.Is(err, ErrCWECatalogDuplicateID) {
		t.Fatalf("duplicate err = %v", err)
	}
	if _, err := ParseCWECatalog([]byte("PK\x03\x04not a zip"), "bad.zip"); !errors.Is(err, ErrCWECatalogParseFailed) {
		t.Fatalf("bad zip err = %v", err)
	}
}

func TestCompareCWEVersion(t *testing.T) {
	if CompareCWEVersion("4.9", "4.10") >= 0 || CompareCWEVersion("4.10", "4.9") <= 0 || CompareCWEVersion("4.19", "4.19") != 0 {
		t.Fatal("version comparison broken")
	}
}
