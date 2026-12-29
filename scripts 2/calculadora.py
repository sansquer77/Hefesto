"""Intercâmbio documental com a calculadora V7.0, sem calcular risco."""
from datetime import date, datetime, timezone
import json
import re

from governanca import check

TIERS = ["Tier 0", "Tier 1", "Tier 2", "Tier 3 ou inferior", "Tier 99"]
YES_NO = ["Sim", "Não"]
OPTIONS = {
    "efetivo": YES_NO + ["Oportunidade de Melhoria"],
    "expo": ["", "Internet", "Parceiros", "Rede interna"],
    "priv": ["", "Usuário comum", "Nenhum (sem login)", "Privilegiado / administrador"],
    "det": ["", "Detectado e contido", "Detectado com alerta, sem resposta", "Não detectado"],
    "tech": ["", "Especialista", "Focado", "Iniciante", "Profissional", "Experiente"],
    "exploitMaturity": ["", "Exploração ativa observada", "Nenhum conhecido", "PoC pública"],
    "cont": YES_NO, "recorrente": YES_NO, "recorrenciaConfirmada": YES_NO,
    "mitig": YES_NO, "atq": YES_NO, "atqRel": [""] + YES_NO,
}
FLAGS = {"imp":"DFGHIJKL", "viab":"ARUXZ"}


def preview(records, rows, findings):
    first = records[0][0]
    m = first["manifesto"]
    tests = []
    check(rows, "Anexe todos os relatórios da versão, inclusive os sem achados.")
    for support in m["evidencias"]:
        sha, task = support["sha256"], support["tarefa"]
        matches = [f for f in findings if f["sha256"] == sha]
        totals = [text for _, _, text, key in rows if key == sha and
                  text.startswith(("Achados confirmados —", "Total de achados —"))]
        counts = [re.fullmatch(r".+? —\s*([0-9]+)\s*", t) for t in totals]
        check(all(c and int(c[1]) == len(matches) for c in counts) and (matches or counts),
              f"Contagem divergente na tarefa {task}. Confira os títulos individuais e o total.")
        for finding in matches:
            title = finding["trecho_nao_validado"].splitlines()[0]
            tests.append(dict(task=task, desc=re.sub(r"^(?:\d+\.\s+)?\[[^]]*\]\s*", "", title),
                              cwe=finding["cwe"], status=finding["situacao"], origin=sha+":"+str(finding["linha"])))
        if not matches:
            tests.append(dict(task=task, desc=f"{task} — sem vulnerabilidade confirmada",
                              cwe="", status="Zero achados declarados", origin=sha+":0"))
    return dict(tests=tests, tiers=TIERS, options=OPTIONS, flags=FLAGS,
                meta=dict(empresa=m["empresa"], titulo=m["campanha"], os="", autor=first["autor"],
                          data=datetime.now(timezone.utc).date().isoformat(), rev=str(m["versao"]), obj=""))


def text(obj, key, required=False):
    value = obj.get(key, "")
    check(isinstance(value, str) and len(value)<=4000 and (not required or value.strip()),
          f"Confira o campo {key}.")
    return value.strip()


def export(info, form):
    check(form.get("confirmed") is True, "Confirme a cobertura e os valores da régua.")
    meta = info["meta"].copy()
    for field in ("titulo","os","obj","data"):
        meta[field] = text(form,field,True)
    date.fromisoformat(meta["data"])
    apps = []
    codes = set()
    for app in form["apps"]:
        row = {k:text(app,k,True) for k in ("sigla","nome","tier","bia")}
        check(row["tier"] in TIERS and row["bia"] in YES_NO and row["sigla"].casefold() not in codes,
              "Confira a sigla única, Tier e BIA de cada aplicação.")
        codes.add(row["sigla"].casefold())
        apps.append(row)
    meta["apps"] = apps
    tests = info["tests"]
    entries = form["entries"]
    check(len(tests) <= len(entries) <= 500, "Confira a cobertura dos testes.")
    results = []
    seen = set()
    for i, entry in enumerate(entries):
        source = tests[i] if i < len(tests) else None
        check(entry.get("origin") == (source["origin"] if source else "manual"),
              "A lista de testes mudou. Gere uma nova prévia.")
        check(entry.get("cwe","") == (source["cwe"] if source else ""),
              "A classificação mudou. Gere uma nova prévia.")
        item = text(entry,"item",True)
        check(item.casefold() not in seen, "Há itens repetidos na calculadora.")
        seen.add(item.casefold())
        sigla = text(entry,"sigla",True)
        check(any(a["sigla"]==sigla for a in apps), "Informe uma sigla cadastrada para cada teste.")
        result = dict(id=i+1,item=item,desc=text(entry,"desc",True),cwe=entry.get("cwe",""),
                      collapsed=True,imported=False,src=None,sigla=sigla)
        for key, values in OPTIONS.items():
            check(entry.get(key) in values, f"Confira {key} no item {item}.")
            result[key] = entry[key]
        for key, flags in FLAGS.items():
            check(all(entry[key].get(k) in YES_NO for k in flags), "Confira impactos e viabilidade.")
            result[key] = {k:entry[key][k] for k in flags}
        result.update(mImp="Moderado",mViab="Limitada",mRisk="Baixo",
                      recorrenciaRef=text(entry,"recorrenciaRef",result["recorrente"]=="Sim"),
                      mitigDesc=text(entry,"mitigDesc",result["mitig"]=="Sim"),
                      riscoOverride="",riscoJust="",ptOverride="",ptJust="",ptResp="",ptData="")
        results.append(result)
    payload = dict(schemaVersion=7,regua="V7.0",meta=meta,vulns=results,
                   mit=dict(just=text(form,"just"),gaugeOverride="",gaugeJust=""))
    return json.dumps(payload,ensure_ascii=False,indent=2).encode()

