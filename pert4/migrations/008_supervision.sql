-- Migration 008 (D.2): pembimbing tugas akhir untuk entity students
CREATE TABLE IF NOT EXISTS supervisors (
    id               SERIAL       PRIMARY KEY,
    name             VARCHAR(120) NOT NULL,
    quota            INTEGER      NOT NULL CHECK (quota > 0),
    supervised_count INTEGER      NOT NULL DEFAULT 0,
    version          INTEGER      NOT NULL DEFAULT 1,
    CONSTRAINT supervisors_within_quota
        CHECK (supervised_count >= 0 AND supervised_count <= quota)
);

-- UNIQUE (student_id): satu mahasiswa hanya boleh punya SATU pembimbing.
CREATE TABLE IF NOT EXISTS supervisions (
    id            BIGSERIAL   PRIMARY KEY,
    student_id    INTEGER     NOT NULL UNIQUE REFERENCES students(id)    ON DELETE CASCADE,
    supervisor_id INTEGER     NOT NULL        REFERENCES supervisors(id) ON DELETE CASCADE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS supervisions_supervisor_idx ON supervisions (supervisor_id);

INSERT INTO permissions (name, description) VALUES
    ('supervision:manage', 'Menetapkan dan mengganti pembimbing, mengubah kuota pembimbing')
ON CONFLICT (name) DO NOTHING;
INSERT INTO role_permissions (role_name, permission_name) VALUES
    ('admin', 'supervision:manage')
ON CONFLICT DO NOTHING;

INSERT INTO supervisors (name, quota)
SELECT v.name, v.quota FROM (VALUES
    ('Dr. Pembimbing A', 3), ('Dr. Pembimbing B', 3), ('Dr. Pembimbing C', 10)
) AS v(name, quota)
WHERE NOT EXISTS (SELECT 1 FROM supervisors);
