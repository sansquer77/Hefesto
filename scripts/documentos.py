"""Exportações locais. Os arquivos de entrada são dados, nunca instruções."""
from datetime import datetime, timezone
from io import BytesIO
from pathlib import Path
import re
import classificacoes
import catalogo
from xml.sax.saxutils import escape

from docx import Document
from docx.shared import Pt
from reportlab.lib.pagesizes import A4
from reportlab.lib.styles import ParagraphStyle
from reportlab.platypus import SimpleDocTemplate, Paragraph
from governanca import MARK, NOTICE, check, digest, read_file, require, canonical_hash

LOGO = Path(__file__).parent / "painel_web/hefesto.jpg"
DOCS = Path(__file__).resolve().parents[1] / "docs"
PROMPT = "e86b23b0fa1436f3570fcf042383df375d9347967097013e6371e065c1a25ebf"
MODEL = "74ce458abfe32f7345d69be636712fc9d5a3700c7d936b339209dbaee7958d1c"
PLACEHOLDER = "Preencher aqui o procedimento de teste"


def sources():
    def load(pattern, fingerprint):
        paths = list(DOCS.glob(pattern))
        require(len(paths) == 1, "Modelo ou prompt ausente ou ambíguo.")
        raw = read_file(paths[0], 2000000)
        require(digest(raw) == fingerprint, "Documento de referência alterado. Revisar o mapeamento.")
        return Document(BytesIO(raw))
    prompt = load("Prompt PT Intermediario VF 5.docx", PROMPT)
    rules = "\n".join(p.text for p in prompt.paragraphs)
    require("UFC-A" in rules and "QAR+" in rules, "Regras não localizadas.")
    return load("PTx.1- PT Intermedia*5.docx", MODEL), rules


def save_doc(doc):
    stream = BytesIO()
    doc.save(stream)
    return stream.getvalue()


def put(table, row, col, text):
    cell = table.cell(row, col)
    p = cell.paragraphs[0]
    p.clear()
    run = p.add_run(text)
    run.font.size = Pt(10)


def prepare(strategy):
    doc, _ = sources()
    require(strategy.strip() and strategy.strip() != PLACEHOLDER, "Informe a estratégia aprovada.")
    header = doc.sections[0].header.paragraphs[0]
    logo = header.add_run()
    logo.add_picture(str(LOGO), width=Pt(30))
    logo.add_text("  ")
    header.runs[0]._r.addprevious(logo._r)
    put(doc.tables[1], 1, 0, strategy)
    return save_doc(doc)


def conclusion(raw):
    if raw.startswith(b"PK"):
        from zipfile import ZipFile
        with ZipFile(BytesIO(raw)) as z:
            require(sum(i.file_size for i in z.infolist()) < 32000000, "ROE muito grande.")
        d = Document(BytesIO(raw))
        lines = [p.text for p in d.paragraphs]
        for t in d.tables:
            for row in t.rows:
                lines.append(" ".join(c.text for c in row.cells))
    else:
        lines = raw.decode("utf-8-sig").splitlines()
    matches = []
    for line in lines:
        m = re.match(r"^\s*(?:[-#]+\s*)?(?:breve )?conclusão do teste(?: realizado)?\s*[:—]\s*(.*)$",
                     line.replace("**", ""), flags=re.I)
        if m and m[1].strip():
            matches.append(m[1].strip())
    require(len(matches) <= 1, "Conclusões conflitantes na ROE. Revise a versão.")
    return matches[0] if matches else ""


def evidence(paths, records, findings=None):
    if not paths:
        return []
    with catalogo.opened() as source:
        return _evidence(paths, records, findings, source)


def _evidence(paths, records, findings, source):
    """Verifica os bytes antes de extrair qualquer trecho para a prévia ou exportação."""
    event = records[0][0]
    manifest = event["manifesto"]
    approved = {item["sha256"]: item for item in manifest.get("evidencias", [])}
    seen = set()
    if paths:
        check(records[-1][0].get("atestado") is True and
              records[-1][0].get("manifesto_sha256") == canonical_hash(manifest)
              and records[-1][0].get("roe_sha256") == event["roe_sha256"],
              "Para incluir suportes, conclua a conferência humana da versão vigente.")
    rows = []
    index = classificacoes.catalog() if paths else {}
    for path in paths:
        data = read_file(path, 4000000)
        lines = data.decode("utf-8-sig").splitlines()
        require(lines and lines[0].startswith("# ") and MARK in lines,
                "Selecione relatórios Markdown identificados pelo Hefesto.")
        hits = []
        fenced = False
        sha = digest(data)
        check(sha in approved and sha not in seen, "Relatório não registrado nesta versão, alterado ou repetido.")
        seen.add(sha)
        item = approved[sha]
        expected = {"Campanha": manifest["campanha"], "Versão": str(manifest["versao"]),
                    "Tarefa": item["tarefa"]}
        for key, value in expected.items():
            tags = [line.split(":", 1)[1].strip() for line in lines if line.startswith(key + ":")]
            check(tags == [value] or (not tags and "conciliacao" in item),
                  "Identificação de campanha, versão ou tarefa ausente ou divergente.")
        title = re.match(r"^# Penetration Test Report — (\S+)", lines[0])
        if title and re.fullmatch(r"[A-Za-z]+[-_]\d+", title[1]):
            check(title[1] == manifest["campanha"], "O título indica outra campanha.")
        for i, line in enumerate(lines):
            if line.startswith("~~~") or line.startswith(chr(96)*3):
                fenced = not fenced
                continue
            if fenced:
                continue
            if re.match(r"^- Confirmed findings:|^- \*\*Total findings", line):
                hits.append((i+1, line.replace("**", "").replace("- Confirmed findings:", "Achados confirmados —").replace("- Total findings:", "Total de achados —")))
            if re.match(r"^#{1,3} (?:\d+\.\s+)?\[", line):
                text = [line.lstrip("# ")]
                for j in range(i+1, len(lines)):
                    item = lines[j].strip()
                    if not item or item.startswith("- **") or item == "## Summary":
                        continue
                    if item.startswith(("#", "**", "---", chr(96)*3, "~~~", MARK)):
                        break
                    text.append(item)
                summary = "\n".join(text)
                require(len(summary) <= 4000, "Resumo extenso demais. Revise a fonte.")
                data, annotated = classificacoes.classify(index, event, sha, i+1, summary, approved[sha]["tarefa"], source)
                if findings is not None:
                    findings.append(data)
                hits.append((i+1, annotated))
        require(hits, "Relatório sem achados ou contagem reconhecível.")
        require(len(rows)+len(hits) <= 150, "Mais de 150 referências. Separe por teste.")
        rows.extend((path.name, number, text, sha) for number, text in hits)
    check(not seen or seen == set(approved), "Inclua todos os relatórios registrados na versão.")
    return rows


def provenance(records, rows):
    event = records[0][0]
    review = records[-1][0]
    m = event["manifesto"]
    notes = [NOTICE, "Referências em texto livre permanecem pendentes de conferência. Somente a ficha de classificação registra a decisão independente."]
    if review.get("atestado"):
        notes.append(f"Conferência humana · {review['autor']} · registro {review['registro']}")
    else:
        notes.append("Sem conferência vigente dos suportes.")
    if rows:
        check(review.get("atestado") is True and review.get("manifesto_sha256") == canonical_hash(m)
              and review.get("roe_sha256") == event["roe_sha256"]
              and {r[3] for r in rows} == {item["sha256"] for item in m.get("evidencias", [])},
              "Evidências sem vínculo conferido.")
        for item in m["evidencias"]:
            names = {r[0] for r in rows if r[3] == item["sha256"]}
            notes.append(f"Tarefa {item['tarefa']} · {', '.join(sorted(names))}")
            if "conciliacao" in item:
                notes.append(f"[LIMITAÇÃO: vínculo legado por conciliação humana {item['conciliacao']}.]")
    return notes


def workpaper(records, raw, strategy, rows, fields):
    event = records[0][0]
    notes = provenance(records, rows)
    require(digest(raw) == event["roe_sha256"], "ROE diferente da registrada.")
    m = event["manifesto"]
    base = prepare(strategy)
    doc = Document(BytesIO(base))
    t = doc.tables
    original = t[1]._tbl.xml
    pending = []

    def value(key):
        if fields.get(key, "").strip():
            return fields[key].strip()
        pending.append(key)
        return f"[PENDÊNCIA: informar {key.lower()}.]"

    today = datetime.now(timezone.utc).strftime("%d/%m/%Y")
    for i, pair in enumerate([(value("Ordem de serviço"), m["campanha"]),
                              (value("Título do teste"), value("Período analisado")),
                              (value("Elaborado por"), today)]):
        for j, text in zip([1, 3], pair):
            put(t[0], i, j, text)
    for i, key in enumerate(["Universo", "Fonte", "Critério", "Amostra"], 1):
        put(t[2], i, 1, value(key))
    limit = "[LIMITAÇÃO: relatórios de suporte não disponibilizados.]"
    if not rows:
        pending.append("Sem suporte")
        put(t[3], 2, 1, limit)
    refs = {}
    for i, (name, line, text, sha) in enumerate(rows, 2):
        ref = refs.setdefault((name, sha), f"E{len(refs)+1:02}")
        if i >= len(t[3].rows):
            t[3].add_row()
        put(t[3], i, 0, "Exame documental")
        put(t[3], i, 1, text.replace("**", ""))
        put(t[3], i, 2, f"{ref} · L{line}")
    put(t[4], 1, 1, "E identifica o relatório de suporte. L indica a linha.")
    result = conclusion(raw)
    if not result:
        pending.append("Conclusão ausente")
        result = "[PENDÊNCIA: conclusão não informada na ROE.]"
    put(t[5], 1, 0, result + ("\n" + limit if not rows else ""))
    put(t[6], 0, 1, value("Elaborado por"))
    put(t[6], 0, 3, today)
    for (name, sha), ref in refs.items():
        t[7].add_row().cells[0].text = f"{ref} · {name}\nSHA-256 {sha}"
    t[7].add_row().cells[0].text = f"{MARK} · {m['roe']} v{m['versao']}\nSHA-256 {event['roe_sha256']}"
    for note in notes:
        t[7].add_row().cells[0].text = note
    output = save_doc(doc)
    check = Document(BytesIO(output))
    require(check.tables[1]._tbl.xml == original, "Estratégia alterada. Exportação interrompida.")
    return output, sorted(set(pending))


def pdf(title, blocks):
    out = BytesIO()
    doc = SimpleDocTemplate(out, pagesize=A4, title=title, leftMargin=48,
                            rightMargin=48, topMargin=78, bottomMargin=60)

    def frame(canvas, document):
        canvas.setFillColorRGB(.06, .07, .09)
        canvas.rect(0, 788, 596, 54, fill=1, stroke=0)
        canvas.setFillColorRGB(1, .44, .04)
        canvas.rect(0, 786, 596, 2, fill=1, stroke=0)
        canvas.drawImage(str(LOGO), 43, 790, width=50, height=50)
        canvas.setFillColorRGB(1, .44, .04)
        canvas.setFont("Helvetica-Bold", 13)
        canvas.drawString(100, 809, "HEFESTO")
        canvas.setFillColorRGB(1, 1, 1)
        canvas.drawString(178, 809, "Auditoria Interna")
        canvas.setFillColorRGB(.29, .30, .34)
        canvas.setFont("Helvetica", 9)
        canvas.drawString(48, 32, MARK + "    |    Confidencial    |    Uso interno")
        canvas.drawRightString(547, 32, f"Página {document.page}")

    story = []
    for size, text in [(22, title), *blocks]:
        style = ParagraphStyle("line", fontName="Helvetica-Bold" if size > 11 else "Helvetica",
                               fontSize=size, leading=size*1.4, spaceAfter=9,
                               textColor="#ad4100" if size > 11 else "#191b20")
        story.append(Paragraph(escape(text).replace("\n", "<br/>"), style))
    doc.build(story, onFirstPage=frame, onLaterPages=frame)
    return out.getvalue()


def campaign_pdf(records, rows, creator):
    first = records[0][0]
    m = first["manifesto"]
    blocks = [(11, f"{m['empresa']}   /   Versão {m['versao']}   /   Responsável na ROE: {m['responsavel']}"),
              (10, f"Iniciada por {creator} · Versão registrada por {first['autor']}"),
              (14, "Período declarado na ROE"), (10, f"{m['inicio']} até {m['fim']}"),
              (10, f"ROE {m['roe']} · SHA-256 {first['roe_sha256']}"),
              (10, f"Ativos {len(m['ativos'])}   /   Exclusões {len(m['exclusoes'])}   /   Infraestrutura {len(m['infraestrutura'])}"),
              (14, "Histórico administrativo")]
    for e, _ in records:
        blocks.append((10, " · ".join(str(e[k]) for k in ("utc", "acao", "autor", "referencia", "soc") if k in e)))
    blocks.append((10, "Hash do último evento da versão   " + records[-1][1]))
    blocks.extend((10, note) for note in provenance(records, rows))
    blocks.append((14, "Referências dos relatórios"))
    for name, line, text, sha in rows:
        blocks.append((10, f"{name} · L{line}\n{text}\nSHA-256 {sha}"))
    if not rows:
        blocks.append((10, "Nenhum relatório de suporte selecionado."))
    return pdf("Campanha " + m["campanha"], blocks)

