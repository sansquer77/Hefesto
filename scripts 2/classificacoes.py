"""Classificação documental independente dos dados da IA."""
import catalogo
import csv
import io
import json
import os
from pathlib import Path
import re

from governanca import MARK, check, digest, read_file, unique

PENDING = "Pendente de conferência"
FIELDS = ("cwe", "justificativa_cwe", "cve", "justificativa_cve", "cvss", "vetor",
          "owasp", "ativo", "recomendacao", "referencias", "revisor", "protocolo")


def catalog():
    path = os.getenv("HEFESTO_CLASSIFICACOES")
    expected = os.getenv("HEFESTO_CLASSIFICACOES_SHA256")
    if not path and not expected:
        return {}
    try:
        raw = read_file(Path(path), 4000000)
        if digest(raw) != expected:
            raise ValueError
        entries = json.loads(raw, object_pairs_hook=unique)
        if not isinstance(entries, list):
            raise ValueError
        index = {}
        for item in entries:
            key = (item["campanha"], item["versao"], item["sha256"], item["linha"])
            if key in index or type(key[1]) is not int or type(key[3]) is not int:
                raise ValueError
            index[key] = item
        return index
    except (ValueError, TypeError, OSError, KeyError, RecursionError):
        check(False, "Registro de classificações inválido ou alterado. Consulte o custodiante.")


def reviewed(item, authors):
    if not item or item.get("conferido") is not True:
        return False
    if any(not isinstance(item.get(k, ""), str) or len(item.get(k, "")) > 1000
           or not item.get(k, "").isprintable() for k in FIELDS):
        return False
    f = {k: item.get(k, "").strip() for k in FIELDS}
    if not all(f[k] for k in ("revisor","protocolo","ativo","recomendacao","referencias")):
        return False
    if f["revisor"].casefold() in authors:
        return False
    refs = f["referencias"].split()
    if not all(r.startswith("https://") for r in refs):
        return False
    for name, pattern, base in (
        ("cwe", r"CWE-[1-9][0-9]*", "https://cwe.mitre.org/data/definitions/{}.html"),
        ("cve", r"CVE-[0-9]{4}-[0-9]{4,}", "https://www.cve.org/CVERecord?id={}"),
    ):
        if bool(f[name]) == bool(f["justificativa_"+name]):
            return False
        for code in f[name].split():
            if not re.fullmatch(pattern, code):
                return False
            if base.format(code[4:] if name == "cwe" else code) not in refs:
                return False
    if not re.fullmatch(r"(?:[0-9](?:\.[0-9])?|10(?:\.0)?)", f["cvss"]):
        return False
    if f["owasp"] and not any(ref.startswith("https://owasp.org/") for ref in refs):
        return False
    if not re.fullmatch(r"CVSS:(?:3[.]0|3[.]1|4[.]0)(?:/[A-Z0-9]+:[A-Z0-9]+)+", f["vetor"]):
        return False
    version, *metrics = f["vetor"].split("/")
    values = dict(pair.split(":") for pair in metrics)
    base = {"AV":"NALP", "AC":"LH", "PR":"NLH"}
    if version == "CVSS:4.0":
        base.update(AT="NP", UI="NPA", VC="NLH", VI="NLH", VA="NLH", SC="NLH", SI="NLH", SA="NLH")
    else:
        base.update(UI="NR", S="UC", C="NLH", I="NLH", A="NLH")
    return len(values) == len(metrics) and all(values.get(k) in list(v) for k,v in base.items())


def classify(index, event, sha, line, summary, task, source):
    m = event["manifesto"]
    key = (m["campanha"], m["versao"], sha, line)
    item = index.get(key)
    valid = reviewed(item, {event.get("autor","").casefold(), m.get("responsavel","").casefold()})
    codes = []
    for k in ("cwe", "cve"):
        value = (item or {}).get(k)
        if isinstance(value, str):
            codes.extend(value.split())
    # Menções livres só servem à consulta. Nunca alimentam os campos aprovados.
    candidates = list(dict.fromkeys(codes or re.findall(
        r"\b(?:"+catalogo.CVE+"|"+catalogo.CWE+r")\b", summary.upper())))
    check(len(candidates) <= 20, "Excesso de identificadores no achado. Revise o suporte.")
    notes = []
    statuses = []
    for code in candidates:
        status, description = catalogo.lookup(source, code)
        statuses.append(status)
        notes.append(f"{code} · {status} · {description}")
    info = source[1] if source else {}
    rationale = (item or {}).get("fundamento", "")
    valid = bool(valid and source and item.get("catalogo_sha256") == info["catalogo_sha256"]
                 and item.get("aplicabilidade_conferida") is True
                 and isinstance(rationale, str) and rationale.isprintable() and 0 < len(rationale.strip()) <= 1000
                 and all(status == "Localizado" for status in statuses))
    state = PENDING
    if valid:
        state = "Validada em catálogo e conferida" if codes else "Não aplicável com justificativa"
    elif any(s in ("Rejeitado", "Descontinuado", "Não localizado nesta versão", "Estado não reconhecido") for s in statuses):
        state = "Referência não validada · " + PENDING
    elif statuses and all(s == "Localizado" for s in statuses):
        state = "Localizada em catálogo · " + PENDING
    data = dict(origem=MARK, campanha=key[0], versao=key[1], tarefa=task, sha256=sha,
                linha=line, situacao=state)
    for k in FIELDS:
        data[k] = item.get(k, "").strip() if valid else ""
    data["cvss_versao"] = data["vetor"].split("/")[0].removeprefix("CVSS:")
    data.update(info)
    data["consulta_catalogo"] = "\n".join(notes)
    data["fundamento"] = rationale if valid else ""
    for k in ("cve", "cwe"):
        data[k+"_estado"] = ("Conferido" if data[k] else "Não aplicável com justificativa") if valid else PENDING
    data["trecho_nao_validado"] = summary
    lines = ["Classificação · " + state]
    if source:
        lines.extend(["CVE List V5 · " + info["cve_commit"] + " · MITRE CWE " + info["cwe_versao"],
                      "Consulta UTC · " + info["consulta_utc"], "Catálogo SHA-256 · " + info["catalogo_sha256"]])
    lines.extend(notes)
    if valid:
        lines.append("Fundamento da decisão · "+rationale)
        lines.extend(k.replace("_"," ").upper()+" · "+data[k] for k in FIELDS if data[k])
    else:
        lines.append("CWE, CVE, CVSS e OWASP sem validação independente.")
    lines.extend(("Trecho da evidência · referências do texto não validadas", summary))
    return data, "\n".join(lines)


def export(findings, fmt):
    check(findings, "Inclua suportes com achados individuais. Contagens isoladas não são achados.")
    if fmt == "json":
        return json.dumps(findings, ensure_ascii=False, indent=2).encode()
    rows = [list(findings[0])] + [list(f.values()) for f in findings]
    if fmt == "csv":
        stream = io.StringIO()
        writer = csv.writer(stream, delimiter=";", quoting=csv.QUOTE_ALL)
        for row in rows:
            writer.writerow(["'"+v if isinstance(v,str) and v.lstrip().startswith(("=","+","-","@"))
                             else v for v in row])
        return stream.getvalue().encode("utf-8-sig")
    check(fmt == "xlsx", "Formato de exportação inválido.")
    from openpyxl import Workbook
    from openpyxl.styles import Font, PatternFill
    book = Workbook()
    sheet = book.active
    sheet.title = "Achados"
    for row in rows:
        sheet.append(row)
        for cell in sheet[sheet.max_row]:
            if isinstance(cell.value, str):
                cell.data_type = "s"
    for cell in sheet[1]:
        cell.fill = PatternFill("solid", fgColor="151820")
        cell.font = Font(color="FF710C", bold=True)
        sheet.column_dimensions[cell.column_letter].width = 34 if cell.column > 6 else 20
    sheet.freeze_panes = "C2"
    sheet.auto_filter.ref = sheet.dimensions
    out = io.BytesIO()
    from openpyxl.drawing.image import Image
    cover = book.create_sheet("Hefesto")
    cover.sheet_view.showGridLines = False
    logo = Image(str(Path(__file__).parent / "painel_web/hefesto.jpg"))
    logo.width = logo.height = 160
    cover.add_image(logo, "B2")
    cover["B11"] = "HEFESTO"
    cover["B11"].font = Font(color="B84400", bold=True, size=16)
    cover["B13"] = "Auditoria Interna · "+MARK
    cover["B15"] = "Campanha"
    cover["C15"] = findings[0]["campanha"]
    cover["C15"].data_type = "s"
    cover["B16"] = "Versão"
    cover["C16"] = findings[0]["versao"]
    cover.column_dimensions["B"].width = 25
    cover.column_dimensions["C"].width = 40
    book.save(out)
    return out.getvalue()

