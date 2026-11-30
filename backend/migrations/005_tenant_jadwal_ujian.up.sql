-- ============================================
-- BASELINE 005 — JADWAL UJIAN
-- Menggabungkan: 028 + 029 (langsung versi final 029)
-- ============================================

CREATE TABLE exam_schedules (
    id                  TEXT PRIMARY KEY,
    subject_id          TEXT NOT NULL,
    tingkat             TEXT NOT NULL,
    jenis_ujian_id      TEXT NOT NULL,
    tanggal             TEXT NOT NULL,
    jam_mulai           TEXT NOT NULL,
    durasi_menit        INTEGER NOT NULL,
    pengawas1_id        TEXT,
    pengawas2_id        TEXT,
    ruang_id            TEXT,
    academic_period_id  TEXT REFERENCES academic_periods(id),
    status              TEXT NOT NULL DEFAULT 'DRAFT',
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_es_subject_tingkat ON exam_schedules(subject_id, tingkat);
CREATE INDEX idx_es_period_fk       ON exam_schedules(academic_period_id);
CREATE INDEX idx_es_tanggal         ON exam_schedules(tanggal);

-- Seed Data (Minimal 3 baris sesuai Hard Rule #6)
-- Asumsi: subject_id 'sub-001' (B.Indo), 'sub-002' (Matematika), jenis_ujian_id 'etype-002' (UAS)
INSERT INTO exam_schedules (id, subject_id, tingkat, jenis_ujian_id, tanggal, jam_mulai, durasi_menit, status, academic_period_id) VALUES
('sch-001', 'sub-001', '10', 'etype-002', '2026-11-26', '08:00', 90, 'DRAFT', '20261'),
('sch-002', 'sub-002', '10', 'etype-002', '2026-11-26', '10:00', 90, 'DRAFT', '20261'),
('sch-003', 'sub-001', '11', 'etype-002', '2026-11-27', '08:00', 90, 'DRAFT', '20261');