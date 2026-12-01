package sqlite

import (
	"cbt-engine-service/internal/cbt/domain"
	"context"
	"database/sql"
	"strings"
)

type SubjectDB struct{ DB *sql.DB }

func NewSubjectDB(db *sql.DB) *SubjectDB { return &SubjectDB{DB: db} }

func (r *SubjectDB) List(ctx context.Context, periodID string) ([]domain.Subject, error) {
	q := `SELECT id, kode, nama, nama_singkat, kelompok, tingkat, COALESCE(jurusan_id,''), COALESCE(academic_period_id,'')
	      FROM subjects
	      WHERE (? = '' OR academic_period_id = ?)
	      ORDER BY tingkat ASC, nama ASC`
	rows, err := r.DB.QueryContext(ctx, q, periodID, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []domain.Subject
	for rows.Next() {
		var s domain.Subject
		if err := rows.Scan(&s.ID, &s.Kode, &s.Nama, &s.NamaSingkat, &s.Kelompok, &s.Tingkat, &s.JurusanID, &s.AcademicPeriodID); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func (r *SubjectDB) GetByID(ctx context.Context, id string) (*domain.Subject, error) {
	q := `SELECT id, kode, nama, nama_singkat, kelompok, tingkat, COALESCE(jurusan_id,''), COALESCE(academic_period_id,'')
	      FROM subjects WHERE id = ?`
	var s domain.Subject
	err := r.DB.QueryRowContext(ctx, q, id).Scan(&s.ID, &s.Kode, &s.Nama, &s.NamaSingkat, &s.Kelompok, &s.Tingkat, &s.JurusanID, &s.AcademicPeriodID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SubjectDB) ExistsKode(ctx context.Context, periodID, kode, excludeID string) (bool, error) {
	var count int
	err := r.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM subjects
		 WHERE LOWER(kode) = LOWER(?) AND id != ? AND (? = '' OR academic_period_id = ?)`,
		kode, excludeID, periodID, periodID).Scan(&count)
	return count > 0, err
}

// CountUsages menghitung referensi subject di lessons & exam_schedules pada periode tertentu.
// periodID kosong => hitung semua periode.
func (r *SubjectDB) CountUsages(ctx context.Context, subjectID, periodID string) (int, error) {
	var count int
	q := `SELECT
	        (SELECT COUNT(*) FROM lessons WHERE subject_id = ? AND (? = '' OR academic_period_id = ?)) +
	        (SELECT COUNT(*) FROM exam_schedules WHERE subject_id = ? AND (? = '' OR academic_period_id = ?))`
	err := r.DB.QueryRowContext(ctx, q,
		subjectID, periodID, periodID,
		subjectID, periodID, periodID,
	).Scan(&count)
	return count, err
}

func (r *SubjectDB) Create(ctx context.Context, s *domain.Subject) error {
	q := `INSERT INTO subjects (id, kode, nama, nama_singkat, kelompok, tingkat, jurusan_id, academic_period_id)
	      VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := r.DB.ExecContext(ctx, q,
		s.ID, s.Kode, s.Nama, s.NamaSingkat, s.Kelompok, s.Tingkat,
		strings.TrimSpace(s.JurusanID), s.AcademicPeriodID)
	return err
}

func (r *SubjectDB) Update(ctx context.Context, s *domain.Subject) error {
	// academic_period_id tidak diubah saat update (tetap pakai existing)
	q := `UPDATE subjects
	      SET kode=?, nama=?, nama_singkat=?, kelompok=?, tingkat=?, jurusan_id=?, updated_at=CURRENT_TIMESTAMP
	      WHERE id=?`
	_, err := r.DB.ExecContext(ctx, q,
		s.Kode, s.Nama, s.NamaSingkat, s.Kelompok, s.Tingkat,
		strings.TrimSpace(s.JurusanID), s.ID)
	return err
}

func (r *SubjectDB) Delete(ctx context.Context, id string) error {
	_, err := r.DB.ExecContext(ctx, `DELETE FROM subjects WHERE id = ?`, id)
	return err
}
