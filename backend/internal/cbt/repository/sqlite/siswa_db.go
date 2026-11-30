package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"

	"cbt-engine-service/internal/cbt/domain"
)

type SiswaDB struct {
	DB *sql.DB
}

func NewSiswaDB(db *sql.DB) *SiswaDB {
	return &SiswaDB{DB: db}
}

func (r *SiswaDB) getActivePeriodID(ctx context.Context) string {
	var id string
	err := r.DB.QueryRowContext(ctx,
		`SELECT id FROM academic_periods WHERE is_active = 1 ORDER BY id DESC LIMIT 1`,
	).Scan(&id)
	if err != nil || id == "" {
		log.Printf("[SiswaDB] getActivePeriodID: no active period (err=%v) — returning empty", err)
		return ""
	}
	return id
}

// 🛑 FUNGSI BARU: Ambil mode ujian dari database jika header kosong
func (r *SiswaDB) GetActiveExamMode(ctx context.Context) string {
	var mode string
	err := r.DB.QueryRowContext(ctx, `SELECT value FROM tenant_settings WHERE key = 'exam_mode' LIMIT 1`).Scan(&mode)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(mode)
}

const siswaCols = `id, nis, COALESCE(nisn, '') AS nisn, nama, jenis_kelamin, COALESCE(tanggal_lahir, '') AS tanggal_lahir, photo_url, created_at, updated_at`

func (r *SiswaDB) scan(row interface{ Scan(...any) error }) (*domain.Siswa, error) {
	var s domain.Siswa
	var photoURL sql.NullString
	var createdAt, updatedAt sql.NullTime
	if err := row.Scan(
		&s.ID, &s.NIS, &s.NISN, &s.Nama, &s.JenisKelamin, &s.TanggalLahir,
		&photoURL, &createdAt, &updatedAt,
	); err != nil {
		return nil, err
	}
	if photoURL.Valid {
		s.PhotoURL = &photoURL.String
	}
	return &s, nil
}

func (r *SiswaDB) List(ctx context.Context, f domain.SiswaFilter) ([]domain.Siswa, error) {
	periodID := f.AcademicPeriodID
	if periodID == "" {
		periodID = r.getActivePeriodID(ctx)
	}
	if periodID == "" {
		return nil, fmt.Errorf("list siswa: tidak ada academic_period aktif")
	}

	q := `
		SELECT 
		s.id, s.nis, COALESCE(s.nisn, '') AS nisn, s.nama, s.jenis_kelamin,
		COALESCE(s.tanggal_lahir, '') AS tanggal_lahir,
		s.photo_url,
		c.id AS class_id, c.nama AS class_nama, c.tingkat
		FROM class_members cm
		JOIN siswa s ON cm.siswa_id = s.id
		JOIN classes c ON c.id = cm.class_id
		WHERE cm.academic_period_id = ? AND cm.is_active = 1`

	args := []any{periodID}

	if f.KelasID != "" {
		q += ` AND cm.class_id = ?`
		args = append(args, f.KelasID)
	}

	if f.Tingkat != "" {
		q += ` AND c.tingkat = ?`
		args = append(args, f.Tingkat)
	}

	if f.Search != "" {
		q += ` AND (s.nama LIKE ? OR s.nis LIKE ? OR COALESCE(s.nisn,'') LIKE ?)`
		like := "%" + f.Search + "%"
		args = append(args, like, like, like)
	}

	q += ` ORDER BY c.tingkat ASC, c.nama ASC, s.nama ASC`

	rows, err := r.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.Siswa{}
	for rows.Next() {
		var s domain.Siswa
		var photoURL sql.NullString

		if err := rows.Scan(
			&s.ID, &s.NIS, &s.NISN, &s.Nama, &s.JenisKelamin, &s.TanggalLahir,
			&photoURL, &s.KelasID, &s.KelasNama, &s.Tingkat,
		); err != nil {
			return nil, err
		}

		if photoURL.Valid {
			s.PhotoURL = &photoURL.String
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *SiswaDB) GetByID(ctx context.Context, id string) (*domain.Siswa, error) {
	q := `SELECT ` + siswaCols + ` FROM siswa WHERE id = ? LIMIT 1`
	row := r.DB.QueryRowContext(ctx, q, id)
	s, err := r.scan(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return s, err
}

func (r *SiswaDB) GetByNIS(ctx context.Context, nis string) (*domain.Siswa, error) {
	q := `SELECT ` + siswaCols + ` FROM siswa WHERE nis = ? LIMIT 1`
	row := r.DB.QueryRowContext(ctx, q, nis)
	s, err := r.scan(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return s, err
}

func (r *SiswaDB) ExistsNIS(ctx context.Context, nis string) (bool, error) {
	var n int
	err := r.DB.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM siswa WHERE nis = ?`, nis).Scan(&n)
	return n > 0, err
}

func (r *SiswaDB) ExistsNISN(ctx context.Context, nisn string) (bool, error) {
	if nisn == "" {
		return false, nil
	}
	var n int
	err := r.DB.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM siswa WHERE nisn = ?`, nisn).Scan(&n)
	return n > 0, err
}

func (r *SiswaDB) Create(ctx context.Context, s *domain.Siswa) error {
	var classPeriodID string
	periodID := classPeriodID
	if periodID == "" {
		periodID = r.getActivePeriodID(ctx)
	}

	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	const q = `INSERT INTO siswa
		(id, nis, nisn, nama, jenis_kelamin, tanggal_lahir,  photo_url)
		VALUES (?, ?, NULLIF(?, ''), ?, ?, NULLIF(?, ''), ?)`
	if _, err = tx.ExecContext(ctx, q,
		s.ID, s.NIS, s.NISN, s.Nama, s.JenisKelamin, s.TanggalLahir,
		s.PhotoURL,
	); err != nil {
		return err
	}

	if s.KelasID != "" {
		cmID := fmt.Sprintf("cm-%s-%s", s.ID, periodID)
		if _, err = tx.ExecContext(ctx, `
		INSERT INTO class_members
			(id, siswa_id, class_id, academic_period_id, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			cmID, s.ID, s.KelasID, periodID,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *SiswaDB) Update(ctx context.Context, s *domain.Siswa) error {
	periodID := r.getActivePeriodID(ctx)
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var oldClassID string
	_ = tx.QueryRowContext(ctx, `SELECT kelas_id FROM siswa WHERE id = ?`, s.ID).Scan(&oldClassID)

	const q = `UPDATE siswa SET
		nis = ?, nisn = NULLIF(?, ''), nama = ?, jenis_kelamin = ?,
		tanggal_lahir = NULLIF(?, ''), kelas_id = ?, kelas_nama = ?,
		status = ?, photo_url = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`
	_, err = tx.ExecContext(ctx, q,
		s.NIS, s.NISN, s.Nama, s.JenisKelamin, s.TanggalLahir,
		s.KelasID, s.KelasNama, s.PhotoURL, s.ID,
	)
	if err != nil {
		return err
	}

	if s.KelasID != "" && s.KelasID != oldClassID {
		_, _ = tx.ExecContext(ctx,
			`UPDATE class_members SET is_active = 0, moved_at = CURRENT_TIMESTAMP WHERE siswa_id = ? AND academic_period_id = ? AND is_active = 1`,
			s.ID, periodID,
		)

		cmID := fmt.Sprintf("cm-%s-%s-%d", s.ID, periodID, time.Now().UnixNano())
		_, err = tx.ExecContext(ctx,
			`INSERT INTO class_members (id, siswa_id, class_id, academic_period_id, is_active) VALUES (?, ?, ?, ?, 1)`,
			cmID, s.ID, s.KelasID, periodID,
		)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *SiswaDB) Delete(ctx context.Context, id string) error {
	_, err := r.DB.ExecContext(ctx, `DELETE FROM siswa WHERE id = ?`, id)
	return err
}

func (r *SiswaDB) Count(ctx context.Context, status string) (int, error) {
	q := `SELECT COUNT(1) FROM siswa`
	args := []any{}
	if status != "" {
		q += ` WHERE status = ?`
		args = append(args, status)
	}
	var n int
	err := r.DB.QueryRowContext(ctx, q, args...).Scan(&n)
	return n, err
}

func (r *SiswaDB) BulkCreate(ctx context.Context, list []domain.Siswa) (int, error) {
	if len(list) == 0 {
		return 0, nil
	}

	periodID := r.getActivePeriodID(ctx)
	if periodID == "" {
		return 0, fmt.Errorf("bulk_create: tidak ada academic_period aktif")
	}

	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	stmtSiswa, err := tx.PrepareContext(ctx, `INSERT INTO siswa
		(id, nis, nisn, nama, jenis_kelamin, tanggal_lahir, photo_url)
		VALUES (?, ?, NULLIF(?, ''), ?, ?, NULLIF(?, ''), NULLIF(?, ''))
		ON CONFLICT(nis) DO NOTHING`)
	if err != nil {
		return 0, err
	}
	defer stmtSiswa.Close()

	stmtCM, err := tx.PrepareContext(ctx, `INSERT INTO class_members
		(id, siswa_id, class_id, academic_period_id, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		ON CONFLICT(siswa_id, academic_period_id) WHERE is_active = 1
		DO UPDATE SET class_id = excluded.class_id, updated_at = CURRENT_TIMESTAMP`)
	if err != nil {
		return 0, err
	}
	defer stmtCM.Close()

	count := 0
	for _, s := range list {
		if s.KelasID == "" {
			continue
		}

		res, err := stmtSiswa.ExecContext(ctx,
			s.ID, s.NIS, s.NISN, s.Nama, s.JenisKelamin, s.TanggalLahir,
			s.PhotoURL,
		)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				continue
			}
			return count, fmt.Errorf("insert siswa %s: %w", s.NIS, err)
		}

		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}

		cmID := fmt.Sprintf("cm-%s-%s", s.ID, periodID)
		if _, err := stmtCM.ExecContext(ctx, cmID, s.ID, s.KelasID, periodID); err != nil {
			return count, fmt.Errorf("insert class_members %s: %w", s.NIS, err)
		}
		count++
	}

	if err := tx.Commit(); err != nil {
		return count, err
	}
	return count, nil
}
