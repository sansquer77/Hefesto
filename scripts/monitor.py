"""Consulta sob demanda de uma réplica segregada do histórico dos agentes."""
from collections import Counter, deque
from contextlib import closing
from datetime import datetime, timezone
import os
from pathlib import Path
import sqlite3
import threading

import auditor
import documentos
from governanca import check, ReviewError


class Monitor:
    def __init__(self, path=None, checkpoint=None):
        self.path = Path(path) if path else None
        self.checkpoint = checkpoint
        self.lock = threading.Lock()
        self.head = None

    def read(self, body, user, export=False):
        check(self.path, "Réplica do Auditor não configurada. Consulte o custodiante.")
        query = body.get("query", "")
        check(isinstance(query, str) and len(query) <= 128, "Busca inválida.")
        query = query.strip().casefold()
        limit = 1000 if export else 50
        rows = deque(maxlen=limit)
        total = matched = 0
        head = auditor.GENESIS
        counts = Counter()
        with self.lock:
            path = self.path
            check(path.is_absolute() and not path.is_symlink() and path.is_file(),
                  "Réplica indisponível. Verifique o caminho e a montagem.")
            for item in [path.parent, path, Path(str(path)+"-wal"), Path(str(path)+"-shm")]:
                check(not item.is_symlink() and not os.access(item, os.W_OK),
                      "Acesso recusado. A réplica e o diretório devem ser somente leitura.")
            required = {h for h in (self.head, self.checkpoint) if h}
            try:
                with closing(auditor.reader(path)) as db:
                    for total, head, event in auditor.verified(db):
                        required.discard(head)
                        if query and not any(query in str(event[k]).casefold()
                                             for k in ("agent_key","task_id","tool","tool_use_id","status")
                                             if event[k] is not None):
                            continue
                        matched += 1
                        counts["errors"] += int(event["is_error"] is True)
                        counts["requests"] += int(event["phase"] == "requested")
                        counts["results"] += int(event["phase"] == "result")
                        rows.append(dict(event, id=total))
            except (ValueError, TypeError, RecursionError) as exc:
                raise ReviewError("Alerta de integridade. Preserve a réplica e avise Auditoria e SOC.") from exc
            except (OSError, sqlite3.Error) as exc:
                raise ReviewError("Falha na leitura da réplica. Verifique a montagem e o esquema.") from exc
            check(not required, "Checkpoint ausente. Preserve a réplica e avise Auditoria e SOC.")
            self.head = head if total else None
        now = datetime.now(timezone.utc).isoformat(timespec="seconds")
        source = "Réplica de eventos"
        if not export:
            return dict(total=total, matched=matched, counts=counts, rows=list(reversed(rows)),
                        head=head, checked=now, anchored=bool(self.checkpoint), source=source)
        check(body.get("head") == head, "A trilha mudou. Atualize antes de exportar.")
        check(0 < matched <= limit, "Selecione entre 1 e 1000 eventos usando a busca.")
        blocks = [(11, f"{source} · {now} · Emitido por {user}"),
                  (10, f"Eventos selecionados: {matched} de {total} · Busca: {query or 'todas'}"),
                  (10, "SHA-256 final: " + head),
                  (10, "Checkpoint configurado: " + (self.checkpoint or "ausente")),
                  (10, "Verificação local. Sem garantia de cobertura integral ou retenção WORM.")]
        for e in rows:
            blocks.append((10, " · ".join(str(e[k]) if e[k] is not None else "-"
                                          for k in ("id","recorded_at","agent_key","task_id",
                                                    "tool","tool_use_id","phase","status"))
                           + (" · ERRO" if e["is_error"] else "")))
        return documentos.pdf("Auditor | Eventos de agentes", blocks)
