package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"cbt-engine-service/internal/cbt/domain"
)

type SessionDB struct {
	DB *sql.DB
}

func NewSessionDB(db *sql.DB) *SessionDB {
	return &SessionDB{DB: db}
}

// sessionSelectCols — daftar kolom sesi secara konsisten utk scan.
const sessionSelectCols = `id, exam_id, subject_id, tingkat, jurusan_id, semester_id, jenis_ujian_id, session_type, start_time, end_time, status, extended_minutes, created_at`

// sessionJurusanMatch — klausa pencocokan jurusan sesi-mapel vs kelas peserta.
const sessionJurusanMatch = `(es.jurusan_id = '' OR es.jurusan_id IS NULL OR es.jurusan_id = c.jurusan_id)`

func (r *SessionDB) CreateSession(ctx context.Context, s *domain.ExamSession) error {
	const q = `
		INSERT INTO exam_sessions (id, exam_id, subject_id, tingkat, jurusan_id, semester_id, jenis_ujian_id, session_type, start_time, end_time, status, extended_minutes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
		  subject_id = excluded.subject_id,
		  tingkat = excluded.tingkat,
		  jurusan_id = excluded.jurusan_id,
		  semester_id = excluded.semester_id,
		  jenis_ujian_id = excluded.jenis_ujian_id,
		  session_type = excluded.session_type,
		  start_time = excluded.start_time,
		  end_time = excluded.end_time,
		  status = excluded.status,
		  extended_minutes = excluded.extended_minutes`
	_, err := r.DB.ExecContext(ctx, q,
		s.ID, s.ExamID, s.SubjectID, s.Tingkat, s.JurusanID, s.SemesterID, s.JenisUjianID,
		string(s.SessionType),
		s.StartTime.UTC().Format(time.RFC3339),
		s.EndTime.UTC().Format(time.RFC3339),
		s.Status, s.ExtendedMinutes,
	)
	return err
}

func (r *SessionDB) GetSessionByID(ctx context.Context, sessionID string) (*domain.ExamSession, error) {
	q := fmt.Sprintf(`SELECT %s FROM exam_sessions WHERE id = ? LIMIT 1`, sessionSelectCols)
	return r.scanOne(r.DB.QueryRowContext(ctx, q, sessionID))
}

// GetActiveSessionByExam — resolve sesi-mapel dari sebuah exam (via subject+tingkat+jurusan).
func (r *SessionDB) GetActiveSessionByExam(ctx context.Context, examID string) (*domain.ExamSession, error) {
	q := fmt.Sprintf(`
		SELECT %s FROM exam_sessions es
		JOIN exams e ON e.id = ?
		JOIN classes c ON c.id = e.class_id
		WHERE es.subject_id = e.subject_id
		  AND es.tingkat = c.tingkat
		  AND es.jenis_ujian_id = e.jenis_ujian_id
		  AND es.semester_id = e.academic_period_id
		  AND %s
		  AND es.status != 'CLOSED'
		ORDER BY es.start_time ASC LIMIT 1`, sessionSelectCols, sessionJurusanMatch)
	return r.scanOne(r.DB.QueryRowContext(ctx, q, examID))
}

// GetSessionByExam — alias eksplisit utk resolusi sesi-mapel dari exam.
func (r *SessionDB) GetSessionByExam(ctx context.Context, examID string) (*domain.ExamSession, error) {
	return r.GetActiveSessionByExam(ctx, examID)
}

func (r *SessionDB) ListSessionsByExam(ctx context.Context, examID string) ([]domain.ExamSession, error) {
	q := fmt.Sprintf(`SELECT %s FROM exam_sessions WHERE exam_id = ? ORDER BY start_time ASC`, sessionSelectCols)
	rows, err := r.DB.QueryContext(ctx, q, examID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.ExamSession
	for rows.Next() {
		s, err := r.scanRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

func (r *SessionDB) UpdateSessionStatus(ctx context.Context, sessionID, status string) error {
	_, err := r.DB.ExecContext(ctx,
		`UPDATE exam_sessions SET status = ? WHERE id = ?`, status, sessionID)
	return err
}

func (r *SessionDB) AssignParticipantToSession(ctx context.Context, participantID, sessionID string) error {
	const q = `
		INSERT INTO participant_sessions (participant_id, session_id, status)
		VALUES (?, ?, 'ELIGIBLE')
		ON CONFLICT(participant_id, session_id) DO NOTHING`
	_, err := r.DB.ExecContext(ctx, q, participantID, sessionID)
	return err
}

// GetParticipantSession — resolve sesi-mapel peserta via examID + keanggotaan participant_sessions.
func (r *SessionDB) GetParticipantSession(ctx context.Context, participantID, examID string) (*domain.ExamSession, error) {
	q := fmt.Sprintf(`
		SELECT %s FROM exam_sessions es
		JOIN exams e ON e.id = ?
		JOIN classes c ON c.id = e.class_id
		JOIN participant_sessions ps ON ps.session_id = es.id AND ps.participant_id = ?
		WHERE es.subject_id = e.subject_id
		  AND es.tingkat = c.tingkat
		  AND es.jenis_ujian_id = e.jenis_ujian_id
		  AND es.semester_id = e.academic_period_id
		  AND %s
		  AND es.status != 'CLOSED'
		ORDER BY es.start_time ASC LIMIT 1`, sessionSelectCols, sessionJurusanMatch)
	return r.scanOne(r.DB.QueryRowContext(ctx, q, examID, participantID))
}

func (r *SessionDB) MarkParticipantStarted(ctx context.Context, participantID, sessionID string) error {
	_, err := r.DB.ExecContext(ctx,
		`UPDATE participant_sessions SET status = 'IN_PROGRESS'
		 WHERE participant_id = ? AND session_id = ?`, participantID, sessionID)
	return err
}

func (r *SessionDB) MarkParticipantSubmitted(ctx context.Context, participantID, sessionID string) error {
	_, err := r.DB.ExecContext(ctx,
		`UPDATE participant_sessions SET status = 'COMPLETED'
		 WHERE participant_id = ? AND session_id = ?`, participantID, sessionID)
	return err
}

// ============ HELPERS SCAN ============

type rowScanner interface {
	Scan(dest ...any) error
}

func (r *SessionDB) scanOne(row rowScanner) (*domain.ExamSession, error) {
	var s domain.ExamSession
	var startStr, endStr, createdStr string
	var examID, subjectID, jurusanID, semesterID, jenisUjianID sql.NullString

	err := row.Scan(&s.ID, &examID, &subjectID, &s.Tingkat, &jurusanID,
		&semesterID, &jenisUjianID, &s.SessionType,
		&startStr, &endStr, &s.Status, &s.ExtendedMinutes, &createdStr)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.ExamID = examID.String
	s.SubjectID = subjectID.String
	s.JurusanID = jurusanID.String
	s.SemesterID = semesterID.String
	s.JenisUjianID = jenisUjianID.String
	return r.parseTimes(&s, startStr, endStr, createdStr)
}

func (r *SessionDB) scanRow(rows *sql.Rows) (*domain.ExamSession, error) {
	var s domain.ExamSession
	var startStr, endStr, createdStr string
	var examID, subjectID, jurusanID, semesterID, jenisUjianID sql.NullString

	if err := rows.Scan(&s.ID, &examID, &subjectID, &s.Tingkat, &jurusanID,
		&semesterID, &jenisUjianID, &s.SessionType,
		&startStr, &endStr, &s.Status, &s.ExtendedMinutes, &createdStr); err != nil {
		return nil, err
	}
	s.ExamID = examID.String
	s.SubjectID = subjectID.String
	s.JurusanID = jurusanID.String
	s.SemesterID = semesterID.String
	s.JenisUjianID = jenisUjianID.String
	return r.parseTimes(&s, startStr, endStr, createdStr)
}

func (r *SessionDB) parseTimes(s *domain.ExamSession, startStr, endStr, createdStr string) (*domain.ExamSession, error) {
	var err error
	if s.StartTime, err = time.Parse(time.RFC3339, startStr); err != nil {
		return nil, fmt.Errorf("parse start_time: %w", err)
	}
	if s.EndTime, err = time.Parse(time.RFC3339, endStr); err != nil {
		return nil, fmt.Errorf("parse end_time: %w", err)
	}
	if createdStr != "" {
		s.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	}
	return s, nil
}

// sessionItemSelect — SELECT utk SessionListItem (model mapel, GROUP_CONCAT rombel).
const sessionItemSelect = `
	SELECT
		es.id,
		es.exam_id,
		COALESCE(es.subject_id, '') AS subject_id,
		COALESCE(es.tingkat, 0) AS tingkat,
		COALESCE(es.jurusan_id, '') AS jurusan_id,
		COALESCE(s.nama, '') AS subject_nama,
		COALESCE((
			SELECT GROUP_CONCAT(DISTINCT c.nama)
			FROM exams e JOIN classes c ON c.id = e.class_id
			WHERE e.subject_id = es.subject_id
			  AND e.jenis_ujian_id = es.jenis_ujian_id
			  AND e.academic_period_id = es.semester_id
			  AND c.tingkat = es.tingkat
			  AND ` + sessionJurusanMatch + `
		), '') AS class_nama,
		COALESCE((
			SELECT r.nama FROM exam_schedules sch JOIN rooms r ON r.id = sch.ruang_id
			WHERE sch.subject_id = es.subject_id AND sch.tingkat = es.tingkat
			  AND sch.jenis_ujian_id = es.jenis_ujian_id AND sch.academic_period_id = es.semester_id
			  AND sch.tanggal = SUBSTR(es.start_time,1,10) AND sch.jam_mulai = SUBSTR(es.start_time,12,5)
			LIMIT 1), '') AS ruang_nama,
		SUBSTR(es.start_time,1,10) AS tanggal,
		SUBSTR(es.start_time,12,5) AS jam_mulai,
		COALESCE((
			SELECT sch.durasi_menit FROM exam_schedules sch
			WHERE sch.subject_id = es.subject_id AND sch.tingkat = es.tingkat
			  AND sch.jenis_ujian_id = es.jenis_ujian_id AND sch.academic_period_id = es.semester_id
			  AND sch.tanggal = SUBSTR(es.start_time,1,10) AND sch.jam_mulai = SUBSTR(es.start_time,12,5)
			LIMIT 1), 0) AS durasi_menit,
		es.status,
		COALESCE((SELECT token FROM exam_tokens WHERE session_id = es.id AND is_active = 1 LIMIT 1), '') AS token,
		(SELECT COUNT(*) FROM participant_sessions WHERE session_id = es.id) AS participant_count,
		(SELECT COUNT(*) FROM participant_sessions WHERE session_id = es.id AND status = 'COMPLETED') AS completed_count,
		COALESCE(es.extended_minutes, 0) AS extended_minutes
	FROM exam_sessions es
	JOIN subjects s ON s.id = es.subject_id
	WHERE 1=1`

func (r *SessionDB) scanItems(rows *sql.Rows) ([]domain.SessionListItem, error) {
	var out []domain.SessionListItem
	for rows.Next() {
		var s domain.SessionListItem
		if err := rows.Scan(
			&s.ID, &s.ExamID, &s.SubjectID, &s.Tingkat, &s.JurusanID,
			&s.SubjectNama, &s.ClassNama, &s.RuangNama,
			&s.Tanggal, &s.JamMulai, &s.DurasiMenit,
			&s.Status, &s.Token,
			&s.ParticipantCount, &s.CompletedCount, &s.ExtendedMinutes,
		); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ListSessions — legacy (proctor/admin by examID). Resolve sesi-mapel via exam.
func (r *SessionDB) ListSessions(ctx context.Context, examID string, activeOnly bool) ([]domain.SessionListItem, error) {
	now := time.Now().Format(time.RFC3339)
	q := sessionItemSelect
	args := []any{}
	if examID != "" {
		q += ` AND EXISTS (
			SELECT 1 FROM exams e JOIN classes c ON c.id = e.class_id
			WHERE e.id = ? AND e.subject_id = es.subject_id
			  AND e.jenis_ujian_id = es.jenis_ujian_id
			  AND e.academic_period_id = es.semester_id
			  AND c.tingkat = es.tingkat
			  AND ` + sessionJurusanMatch + `)`
		args = append(args, examID)
	}
	if activeOnly {
		q += ` AND es.start_time <= ? AND es.end_time > ? AND es.status != 'CLOSED'`
		args = append(args, now, now)
	}
	q += ` ORDER BY es.start_time DESC LIMIT 100`
	rows, err := r.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return r.scanItems(rows)
}

// ListSessionsAdmin — monitoring admin: filter tingkat + periode + jenis ujian, sort ASC.
func (r *SessionDB) ListSessionsAdmin(ctx context.Context, tingkat, academicPeriodID, examTypeID string) ([]domain.SessionListItem, error) {
	// FIX: Hapus JOIN exam_types, filter via semester_id + tingkat saja
	q := strings.Replace(sessionItemSelect, "WHERE 1=1", "WHERE es.semester_id = ?", 1)
	args := []any{academicPeriodID}
	if tingkat != "" {
		if t, err := strconv.Atoi(tingkat); err == nil {
			q += ` AND es.tingkat = ?`
			args = append(args, t)
		}
	}
	q += ` ORDER BY es.start_time ASC LIMIT 200`
	rows, err := r.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return r.scanItems(rows)
}

// UpdateSessionStartAndStatus — set start=now, end=now+durasi+extended.
// Durasi sesi-mapel diambil dari representative exam (semua exam se-mapel berdurasi sama).
func (r *SessionDB) UpdateSessionStartAndStatus(ctx context.Context, sessionID, status string) error {
	var duration, extended int
	err := r.DB.QueryRowContext(ctx, `
		SELECT COALESCE(e.duration_minutes,0), es.extended_minutes
		FROM exam_sessions es
		JOIN exams e ON e.subject_id = es.subject_id
			AND e.jenis_ujian_id = es.jenis_ujian_id
			AND e.academic_period_id = es.semester_id
		JOIN classes c ON c.id = e.class_id AND c.tingkat = es.tingkat
			AND `+sessionJurusanMatch+`
		WHERE es.id = ? LIMIT 1`, sessionID).Scan(&duration, &extended)
	if err != nil {
		return err
	}

	now := time.Now()
	endTime := now.Add(time.Duration(duration+extended) * time.Minute)
	startStr := now.Format(time.RFC3339)
	endStr := endTime.Format(time.RFC3339)

	_, err = r.DB.ExecContext(ctx,
		`UPDATE exam_sessions SET start_time = ?, end_time = ?, status = ? WHERE id = ?`,
		startStr, endStr, status, sessionID)
	if err != nil {
		return err
	}

	// Sinkronkan exam record anggota (per kelas) agar soal/timer konsisten.
	_, _ = r.DB.ExecContext(ctx, `
		UPDATE exams SET start_time = ?, end_time = ?
		WHERE subject_id = (SELECT subject_id FROM exam_sessions WHERE id = ?)
		  AND jenis_ujian_id = (SELECT jenis_ujian_id FROM exam_sessions WHERE id = ?)
		  AND academic_period_id = (SELECT semester_id FROM exam_sessions WHERE id = ?)
		  AND class_id IN (
			SELECT c.id FROM classes c WHERE c.tingkat = (SELECT tingkat FROM exam_sessions WHERE id = ?)
			  AND ((SELECT jurusan_id FROM exam_sessions WHERE id = ?) = ''
			       OR (SELECT jurusan_id FROM exam_sessions WHERE id = ?) IS NULL
			       OR c.jurusan_id = (SELECT jurusan_id FROM exam_sessions WHERE id = ?))
		  )`,
		startStr, endStr, sessionID, sessionID, sessionID, sessionID, sessionID, sessionID, sessionID)

	return err
}

// SyncSessionsFromSchedule — generate 1 sesi per (mapel + tingkat + jurusan + tanggal + jam).
// Filter: status PUBLISHED, skip istirahat (jam_mulai/tanggal kosong), periode + jenis ujian (id/kode).
func (r *SessionDB) SyncSessionsFromSchedule(ctx context.Context, academicPeriodID, examTypeID string) (int, error) {
	const q = `
		INSERT INTO exam_sessions (id, exam_id, subject_id, tingkat, jurusan_id, semester_id, jenis_ujian_id, session_type, start_time, end_time, status, extended_minutes)
		SELECT
			'SES-' || sch.subject_id || '-' || sch.tingkat || '-' || COALESCE(NULLIF(s.jurusan_id,''),'UMUM') || '-' || sch.tanggal || '-' || sch.jam_mulai,
			'',
			sch.subject_id,
			sch.tingkat,
			NULLIF(s.jurusan_id,''),
			sch.academic_period_id,
			sch.jenis_ujian_id,
			'REGULER',
			sch.tanggal || ' ' || sch.jam_mulai,
			datetime(sch.tanggal || ' ' || sch.jam_mulai, '+' || sch.durasi_menit || ' minutes'),
			'SCHEDULED',
			0
		FROM exam_schedules sch
		JOIN subjects s ON s.id = sch.subject_id
		JOIN exam_types et ON et.id = sch.jenis_ujian_id
		WHERE sch.academic_period_id = ?
		  AND (et.kode = ? OR et.id = ?)
		  AND sch.status = 'PUBLISHED'
		  AND sch.jam_mulai != ''
		  AND sch.tanggal != ''
		  AND NOT EXISTS (
			  SELECT 1 FROM exam_sessions es
			  WHERE es.subject_id = sch.subject_id
			    AND es.tingkat = sch.tingkat
			    AND COALESCE(es.jurusan_id,'') = COALESCE(NULLIF(s.jurusan_id,''),'')
			    AND es.semester_id = sch.academic_period_id
			    AND es.jenis_ujian_id = sch.jenis_ujian_id
			    AND SUBSTR(es.start_time,1,10) = sch.tanggal
			    AND SUBSTR(es.start_time,12,5) = sch.jam_mulai
		  )`
	res, err := r.DB.ExecContext(ctx, q, academicPeriodID, examTypeID, examTypeID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

// ExtendSession — tambah waktu (akumulasi extended_minutes + geser end_time).
func (r *SessionDB) ExtendSession(ctx context.Context, sessionID string, minutes int) error {
	_, err := r.DB.ExecContext(ctx,
		`UPDATE exam_sessions
		 SET extended_minutes = extended_minutes + ?,
		     end_time = datetime(end_time, '+' || ? || ' minutes')
		 WHERE id = ?`,
		minutes, minutes, sessionID)
	return err
}

// GetSessionDetail — ambil detail satu sesi untuk monitoring admin.
// Reuse sessionItemSelect dengan filter WHERE es.id = ?
func (r *SessionDB) GetSessionDetail(ctx context.Context, sessionID, academicPeriodID string) (*domain.SessionListItem, error) {
	q := sessionItemSelect + ` AND es.id = ? AND es.semester_id = ? LIMIT 1`
	rows, err := r.DB.QueryContext(ctx, q, sessionID, academicPeriodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items, err := r.scanItems(rows)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, nil
	}
	return &items[0], nil
}

// GetSessionParticipants — ambil daftar peserta sesi untuk monitoring admin.
// Structural JOIN: siswa + class_members + classes + participant_sessions + exam_results.
// Status mapping: ELIGIBLE→BELUM_MULAI, IN_PROGRESS→AKTIF, COMPLETED→SELESAI, BLOCKED→TERBLOKIR
func (r *SessionDB) GetSessionParticipants(ctx context.Context, sessionID, academicPeriodID string) ([]domain.SessionParticipant, error) {
	const q = `
		SELECT
			s.id AS student_id,
			COALESCE(s.nisn, s.nis) AS nisn,
			s.nama AS name,
			c.nama AS rombel_name,
			CASE
				WHEN ps.status = 'IN_PROGRESS' THEN 'AKTIF'
				WHEN ps.status = 'COMPLETED'   THEN 'SELESAI'
				WHEN ps.status = 'BLOCKED'     THEN 'TERBLOKIR'
				ELSE 'BELUM_MULAI'
			END AS status,
			er.final_score,
			er.submitted_at
		FROM exam_sessions es
		JOIN classes c
			ON c.tingkat = es.tingkat
		   AND (es.jurusan_id = '' OR es.jurusan_id IS NULL OR c.jurusan_id = es.jurusan_id)
		JOIN class_members cm
			ON cm.class_id = c.id
		   AND cm.is_active = 1
		JOIN siswa s
			ON s.id = cm.siswa_id
		LEFT JOIN participant_sessions ps
			ON ps.participant_id = s.id
		   AND ps.session_id = es.id
		LEFT JOIN exams e
			ON e.subject_id = es.subject_id
		   AND e.class_id = c.id
		   AND e.jenis_ujian_id = es.jenis_ujian_id
		   AND e.academic_period_id = es.semester_id
		LEFT JOIN exam_results er
			ON er.participant_id = s.id
		   AND er.exam_id = e.id
		WHERE es.id = ? AND es.semester_id = ?
		ORDER BY c.nama, s.nama
	`

	rows, err := r.DB.QueryContext(ctx, q, sessionID, academicPeriodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.SessionParticipant
	for rows.Next() {
		var p domain.SessionParticipant
		var finalScore sql.NullFloat64
		var submittedAt sql.NullString
		if err := rows.Scan(&p.StudentID, &p.NISN, &p.Name, &p.RombelName, &p.Status, &finalScore, &submittedAt); err != nil {
			return nil, err
		}
		if finalScore.Valid {
			p.FinalScore = &finalScore.Float64
		}
		if submittedAt.Valid {
			p.SubmittedAt = &submittedAt.String
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
