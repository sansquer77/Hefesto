ALTER TABLE findings
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();
DROP TRIGGER IF EXISTS trg_findings_updated_at ON findings;
CREATE TRIGGER trg_findings_updated_at BEFORE UPDATE ON findings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS environment_kill_chain_reports (
    id                  SMALLINT PRIMARY KEY CHECK (id = 1),
    report              TEXT NOT NULL,
    finding_count       INTEGER NOT NULL DEFAULT 0 CHECK (finding_count >= 0),
    source_updated_at   TIMESTAMPTZ NOT NULL DEFAULT 'epoch',
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
