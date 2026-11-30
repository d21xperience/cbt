package sqlite

import (
	"cbt-engine-service/internal/cbt/domain"
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type ExamScheduleDB struct{ DB *sql.DB }

func NewExamScheduleDB(db *sql.DB) *ExamScheduleDB { return &ExamScheduleDB{DB: db} }

// ListByPeriodID mengambil semua jadwal ujian untuk periode akademik tertentu.
func (r *ExamScheduleDB) ListByPeriodID(ctx context.Context, periodID string, examMode string) ([]domain.ExamSchedule, error) {
	q := `
		SELECT 
			COALESCE(es.id, ''), 
			COALESCE(es.subject_id, ''), 
			COALESCE(es.tingkat, ''),
			COALESCE(es.jenis_ujian_id, ''), 
			COALESCE(es.tanggal, ''), 
			COALESCE(es.jam_mulai, ''), 
			COALESCE(es.durasi_menit, 0), 
			COALESCE(es.pengawas1_id, ''), 
			COALESCE(es.pengawas2_id, ''), 
			COALESCE(es.ruang_id, ''), 
			COALESCE(es.status, 'BELUM_DIJADWALKAN'),
			COALESCE(s.kode, ''), 
			COALESCE(s.nama, ''), 
			COALESCE(et.kode, ''), 
			COALESCE(r.nama, ''), 
			COALESCE(t1.nama, ''), 
			COALESCE(t2.nama, ''),
			COALESCE(es.academic_period_id, '')
		FROM exam_schedules es
		JOIN subjects s ON s.id = es.subject_id
		LEFT JOIN exam_types et ON et.id = es.jenis_ujian_id
		LEFT JOIN rooms r ON r.id = es.ruang_id
		LEFT JOIN teachers t1 ON t1.id = es.pengawas1_id
		LEFT JOIN teachers t2 ON t2.id = es.pengawas2_id
		WHERE es.academic_period_id = ?`

	args := []any{periodID}

	if examMode != "" {
		q += ` AND et.kode = ?`
		args = append(args, examMode)
	}

	q += ` ORDER BY es.tingkat ASC, s.nama ASC, es.tanggal ASC`

	rows, err := r.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.ExamSchedule
	for rows.Next() {
		var es domain.ExamSchedule
		err := rows.Scan(
			&es.ID,
			&es.SubjectID,
			&es.Tingkat,
			&es.JenisUjianID,
			&es.Tanggal,
			&es.JamMulai,
			&es.DurasiMenit,
			&es.Pengawas1ID,
			&es.Pengawas2ID,
			&es.RuangID,
			&es.Status,
			&es.SubjectKode,
			&es.SubjectNama,
			&es.JenisUjianKode,
			&es.RuangNama,
			&es.Pengawas1Nama,
			&es.Pengawas2Nama,
			&es.AcademicPeriodID,
		)
		if err != nil {
			return nil, err
		}
		list = append(list, es)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *ExamScheduleDB) List(ctx context.Context) ([]domain.ExamSchedule, error) {
	// Sementara arahkan ke ListByPeriodID dengan periode aktif jika perlu,
	// atau implementasi query tanpa filter periode.
	// Untuk sekarang, kita bisa mengembalikan list kosong atau implementasi yang sama.
	return []domain.ExamSchedule{}, nil
}

func (r *ExamScheduleDB) Create(ctx context.Context, es *domain.ExamSchedule) error {
	q := `INSERT INTO exam_schedules (id, subject_id, tingkat, jenis_ujian_id, tanggal, jam_mulai, durasi_menit, pengawas1_id, pengawas2_id, ruang_id, status, academic_period_id) 
	      VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := r.DB.ExecContext(ctx, q, es.ID, es.SubjectID, es.Tingkat, es.JenisUjianID, es.Tanggal, es.JamMulai, es.DurasiMenit,
		es.Pengawas1ID, es.Pengawas2ID, es.RuangID, es.Status, es.AcademicPeriodID)
	return err
}

func (r *ExamScheduleDB) Update(ctx context.Context, es *domain.ExamSchedule) error {
	q := `UPDATE exam_schedules SET subject_id=?, tingkat=?, jenis_ujian_id=?, tanggal=?, jam_mulai=?, durasi_menit=?, pengawas1_id=?, pengawas2_id=?, ruang_id=?, status=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`
	_, err := r.DB.ExecContext(ctx, q, es.SubjectID, es.Tingkat, es.JenisUjianID, es.Tanggal, es.JamMulai, es.DurasiMenit,
		es.Pengawas1ID, es.Pengawas2ID, es.RuangID, es.Status, es.ID)
	return err
}

func (r *ExamScheduleDB) Delete(ctx context.Context, id string) error {
	_, err := r.DB.ExecContext(ctx, `DELETE FROM exam_schedules WHERE id = ?`, id)
	return err
}

func (r *ExamScheduleDB) GetActivePeriodID(ctx context.Context) string {
	var id string
	_ = r.DB.QueryRowContext(ctx, `SELECT id FROM academic_periods WHERE is_active = 1 LIMIT 1`).Scan(&id)
	// if id == "" {
	// 	id = "20251"
	// }
	return id
}

// CreateWithSync menyimpan jadwal ujian dan menyinkronkannya ke tabel exams,
// exam_sessions, dan participant_sessions dalam satu transaksi (tx).
func (r *ExamScheduleDB) CreateWithSync(ctx context.Context, es *domain.ExamSchedule) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	qInsert := `INSERT INTO exam_schedules (id, subject_id, tingkat, jenis_ujian_id, tanggal, jam_mulai, durasi_menit, pengawas1_id, pengawas2_id, ruang_id, status, academic_period_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	_, err = tx.ExecContext(ctx, qInsert, es.ID, es.SubjectID, es.Tingkat, es.JenisUjianID, es.Tanggal, es.JamMulai, es.DurasiMenit, es.Pengawas1ID, es.Pengawas2ID, es.RuangID, es.Status, es.AcademicPeriodID)
	if err != nil {
		return err
	}

	var subjectNama string
	qSubject := `SELECT nama FROM subjects WHERE id = ?`
	err = tx.QueryRowContext(ctx, qSubject, es.SubjectID).Scan(&subjectNama)
	if err != nil {
		return fmt.Errorf("gagal query subject: %w", err)
	}

	var examTypeNama string
	err = tx.QueryRowContext(ctx, `SELECT nama FROM exam_types WHERE id = ?`, es.JenisUjianID).Scan(&examTypeNama)
	if err != nil {
		return fmt.Errorf("gagal query exam_type: %w", err)
	}

	title := fmt.Sprintf("%s - %s (Tingkat %s)", subjectNama, examTypeNama, es.Tingkat)
	startTimeStr := fmt.Sprintf("%sT%s:00+07:00", es.Tanggal, es.JamMulai)
	startTime, _ := time.Parse(time.RFC3339, startTimeStr)
	endTimeStr := startTime.Add(time.Duration(es.DurasiMenit) * time.Minute).Format(time.RFC3339)

	// Sinkronisasi ke tabel EXAMS untuk SEMUA kelas di tingkat ini
	// 1. Cari semua class_id yang ada di tingkat ini
	qClasses := `SELECT id FROM classes WHERE tingkat = ?`
	rows, err := tx.QueryContext(ctx, qClasses, es.Tingkat)
	if err != nil {
		return fmt.Errorf("gagal query classes: %w", err)
	}
	defer rows.Close()

	var classIDs []string
	for rows.Next() {
		var cid string
		if err := rows.Scan(&cid); err == nil {
			classIDs = append(classIDs, cid)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("gagal iterasi classes: %w", err)
	}

	// 2. Untuk setiap kelas, lakukan find-or-create exam
	for _, classID := range classIDs {
		var examID string
		qFind := `SELECT id FROM exams WHERE subject_id = ? AND class_id = ? AND jenis_ujian_id = ? AND academic_period_id = ? LIMIT 1`
		err = tx.QueryRowContext(ctx, qFind, es.SubjectID, classID, es.JenisUjianID, es.AcademicPeriodID).Scan(&examID)

		if err == sql.ErrNoRows {
			// Buat exam baru
			examID = uuid.NewString()
			qInsExam := `INSERT INTO exams (id, title, duration_minutes, start_time, end_time, subject_id, class_id, jenis_ujian_id, academic_period_id, tenant_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'default')`
			_, err = tx.ExecContext(ctx, qInsExam, examID, title, es.DurasiMenit, startTimeStr, endTimeStr, es.SubjectID, classID, es.JenisUjianID, es.AcademicPeriodID)
			if err != nil {
				return fmt.Errorf("gagal membuat exam baru: %w", err)
			}
		} else if err != nil {
			return err
		} else {
			// Update exam yang sudah ada
			qUpdExam := `UPDATE exams SET title=?, duration_minutes=?, start_time=?, end_time=? WHERE id=?`
			_, err = tx.ExecContext(ctx, qUpdExam, title, es.DurasiMenit, startTimeStr, endTimeStr, examID)
			if err != nil {
				return err
			}
		}

		// 3. Sinkronisasi ke exam_sessions
		var sessionID string
		err = tx.QueryRowContext(ctx, `SELECT id FROM exam_sessions WHERE exam_id = ? LIMIT 1`, examID).Scan(&sessionID)
		if err == sql.ErrNoRows {
			sessionID = uuid.NewString()
			qInsSess := `INSERT INTO exam_sessions (id, exam_id, semester_id, session_type, start_time, end_time, status) VALUES (?, ?, ?, 'REGULER', ?, ?, 'SCHEDULED')`
			_, err = tx.ExecContext(ctx, qInsSess, sessionID, examID, es.AcademicPeriodID, startTimeStr, endTimeStr)
			if err != nil {
				return fmt.Errorf("gagal membuat session baru: %w", err)
			}
		} else if err != nil {
			return err
		} else {
			qUpdSess := `UPDATE exam_sessions SET start_time=?, end_time=?, semester_id=? WHERE id=?`
			_, err = tx.ExecContext(ctx, qUpdSess, startTimeStr, endTimeStr, es.AcademicPeriodID, sessionID)
			if err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// UpdateWithSync — Logikanya sama dengan CreateWithSync, tapi diawali dengan UPDATE jadwal.
func (r *ExamScheduleDB) UpdateWithSync(ctx context.Context, es *domain.ExamSchedule) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	qUpd := `UPDATE exam_schedules SET subject_id=?, tingkat=?, jenis_ujian_id=?, tanggal=?, jam_mulai=?, durasi_menit=?, pengawas1_id=?, pengawas2_id=?, ruang_id=?, status=?, academic_period_id=? WHERE id=?`
	_, err = tx.ExecContext(ctx, qUpd, es.SubjectID, es.Tingkat, es.JenisUjianID, es.Tanggal, es.JamMulai, es.DurasiMenit, es.Pengawas1ID, es.Pengawas2ID, es.RuangID, es.Status, es.AcademicPeriodID, es.ID)
	if err != nil {
		return err
	}

	var subjectNama string
	qSubject := `SELECT nama FROM subjects WHERE id = ?`
	err = tx.QueryRowContext(ctx, qSubject, es.SubjectID).Scan(&subjectNama)
	if err != nil {
		return fmt.Errorf("gagal query subject: %w", err)
	}

	var examTypeNama string
	err = tx.QueryRowContext(ctx, `SELECT nama FROM exam_types WHERE id = ?`, es.JenisUjianID).Scan(&examTypeNama)
	if err != nil {
		return fmt.Errorf("gagal query exam_type: %w", err)
	}

	title := fmt.Sprintf("%s - %s (Tingkat %s)", subjectNama, examTypeNama, es.Tingkat)
	startTimeStr := fmt.Sprintf("%sT%s:00+07:00", es.Tanggal, es.JamMulai)
	startTime, _ := time.Parse(time.RFC3339, startTimeStr)
	endTimeStr := startTime.Add(time.Duration(es.DurasiMenit) * time.Minute).Format(time.RFC3339)

	// Update exams dan sessions yang terkait
	qClasses := `SELECT id FROM classes WHERE tingkat = ?`
	rows, err := tx.QueryContext(ctx, qClasses, es.Tingkat)
	if err != nil {
		return fmt.Errorf("gagal query classes: %w", err)
	}
	defer rows.Close()

	var classIDs []string
	for rows.Next() {
		var cid string
		if err := rows.Scan(&cid); err == nil {
			classIDs = append(classIDs, cid)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("gagal iterasi classes: %w", err)
	}

	for _, classID := range classIDs {
		var examID string
		qFind := `SELECT id FROM exams WHERE subject_id = ? AND class_id = ? AND jenis_ujian_id = ? AND academic_period_id = ? LIMIT 1`
		err = tx.QueryRowContext(ctx, qFind, es.SubjectID, classID, es.JenisUjianID, es.AcademicPeriodID).Scan(&examID)

		if err == sql.ErrNoRows {
			examID = uuid.NewString()
			qInsExam := `INSERT INTO exams (id, title, duration_minutes, start_time, end_time, subject_id, class_id, jenis_ujian_id, academic_period_id, tenant_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'default')`
			_, err = tx.ExecContext(ctx, qInsExam, examID, title, es.DurasiMenit, startTimeStr, endTimeStr, es.SubjectID, classID, es.JenisUjianID, es.AcademicPeriodID)
			if err != nil {
				return fmt.Errorf("gagal membuat exam baru: %w", err)
			}
		} else if err != nil {
			return err
		} else {
			qUpdExam := `UPDATE exams SET title=?, duration_minutes=?, start_time=?, end_time=? WHERE id=?`
			_, err = tx.ExecContext(ctx, qUpdExam, title, es.DurasiMenit, startTimeStr, endTimeStr, examID)
			if err != nil {
				return err
			}
		}

		var sessionID string
		err = tx.QueryRowContext(ctx, `SELECT id FROM exam_sessions WHERE exam_id = ? LIMIT 1`, examID).Scan(&sessionID)
		if err == sql.ErrNoRows {
			sessionID = uuid.NewString()
			qInsSess := `INSERT INTO exam_sessions (id, exam_id, semester_id, session_type, start_time, end_time, status) VALUES (?, ?, ?, 'REGULER', ?, ?, 'SCHEDULED')`
			_, err = tx.ExecContext(ctx, qInsSess, sessionID, examID, es.AcademicPeriodID, startTimeStr, endTimeStr)
			if err != nil {
				return fmt.Errorf("gagal membuat session baru: %w", err)
			}
		} else if err != nil {
			return err
		} else {
			qUpdSess := `UPDATE exam_sessions SET start_time=?, end_time=?, semester_id=? WHERE id=?`
			_, err = tx.ExecContext(ctx, qUpdSess, startTimeStr, endTimeStr, es.AcademicPeriodID, sessionID)
			if err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// PublishSchedules — Mengubah status jadwal menjadi PUBLISHED
func (r *ExamScheduleDB) PublishSchedules(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	// Buat query dinamis untuk IN clause
	query := `UPDATE exam_schedules SET status = 'PUBLISHED' WHERE id IN (`
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		if i > 0 {
			query += ","
		}
		query += "?"
		args[i] = id
	}
	query += ")"

	_, err := r.DB.ExecContext(ctx, query, args...)
	return err
}

// SyncMissingSubjects mencari mapel yang belum ada di exam_schedules dan menambahkannya
func (r *ExamScheduleDB) SyncMissingSubjects(ctx context.Context, periodID string, jenisUjianID string) (int, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT id, tingkat FROM subjects
		WHERE id NOT IN (
			SELECT subject_id FROM exam_schedules WHERE academic_period_id = ? AND jenis_ujian_id = ?
		)
	`, periodID, jenisUjianID)
	if err != nil {
		return 0, fmt.Errorf("gagal query missing subjects: %w", err)
	}
	defer rows.Close()

	type SubjectInfo struct {
		ID      string
		Tingkat string
	}
	var subjects []SubjectInfo
	for rows.Next() {
		var s SubjectInfo
		if err := rows.Scan(&s.ID, &s.Tingkat); err != nil {
			return 0, err
		}
		subjects = append(subjects, s)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	inserted := 0
	for _, s := range subjects {
		esID := uuid.NewString()
		_, err = r.DB.ExecContext(ctx, `
			INSERT INTO exam_schedules 
				(id, subject_id, tingkat, jenis_ujian_id, tanggal, jam_mulai, durasi_menit, academic_period_id, status, created_at, updated_at) 
			VALUES 
				(?, ?, ?, ?, '', '', 90, ?, 'DRAFT', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		`, esID, s.ID, s.Tingkat, jenisUjianID, periodID)
		if err != nil {
			return inserted, fmt.Errorf("gagal insert subject %s: %w", s.ID, err)
		}
		inserted++
	}

	return inserted, nil
}
