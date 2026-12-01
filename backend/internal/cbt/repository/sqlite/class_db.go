package sqlite

import (
	"cbt-engine-service/internal/cbt/domain"
	"context"
	"database/sql"
)

type ClassDB struct{ DB *sql.DB }

func NewClassDB(db *sql.DB) *ClassDB { return &ClassDB{DB: db} }

const classSelectQuery = `
	SELECT c.id, c.nama, c.tingkat, COALESCE(c.kurikulum,''), COALESCE(c.jenis_rombel,''),
	       COALESCE(c.jurusan_id,''), COALESCE(j.nama_program_keahlian,''),
	       COALESCE(c.wali_kelas_id,''), COALESCE(NULLIF(c.wali_kelas_nama,''), t.nama, ''),
	       COALESCE(c.ruang_id,''), COALESCE(NULLIF(c.ruang_nama,''), r.nama, ''),
	       (SELECT COUNT(DISTINCT cm.siswa_id) FROM class_members cm JOIN siswa s ON s.id = cm.siswa_id WHERE cm.class_id = c.id AND cm.academic_period_id = c.academic_period_id AND cm.is_active = 1),
	       COALESCE(c.academic_period_id,''), c.created_at, c.updated_at
	FROM classes c
	LEFT JOIN jurusan j ON c.jurusan_id = j.program_keahlian_id
	LEFT JOIN rooms r ON c.ruang_id = r.id
	LEFT JOIN teachers t ON c.wali_kelas_id = t.id
`

func (r *ClassDB) scanClass(row interface{ Scan(...interface{}) error }) (*domain.Class, error) {
	var c domain.Class
	err := row.Scan(
		&c.ID, &c.Nama, &c.Tingkat, &c.Kurikulum, &c.JenisRombel,
		&c.ProgramKeahlianID, &c.NamaJurusan,
		&c.WaliKelasID, &c.WaliKelasNama,
		&c.RuangID, &c.RuangNama, &c.JumlahSiswa,
		&c.AcademicPeriodID, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *ClassDB) ListByPeriodID(ctx context.Context, periodID string) ([]domain.Class, error) {
	q := classSelectQuery + ` WHERE c.academic_period_id = ? ORDER BY c.tingkat ASC, c.nama ASC`
	rows, err := r.DB.QueryContext(ctx, q, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.Class
	for rows.Next() {
		c, err := r.scanClass(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *c)
	}
	return list, rows.Err()
}

func (r *ClassDB) List(ctx context.Context) ([]domain.Class, error) {
	q := classSelectQuery + ` ORDER BY c.tingkat ASC, c.nama ASC`
	rows, err := r.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.Class
	for rows.Next() {
		c, err := r.scanClass(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *c)
	}
	return list, rows.Err()
}

func (r *ClassDB) GetByID(ctx context.Context, id string) (*domain.Class, error) {
	q := classSelectQuery + ` WHERE c.id = ?`
	row := r.DB.QueryRowContext(ctx, q, id)
	c, err := r.scanClass(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return c, err
}

func (r *ClassDB) Create(ctx context.Context, c *domain.Class) error {
	q := `INSERT INTO classes (id, nama, tingkat, kurikulum, jenis_rombel, jurusan_id, 
	      wali_kelas_id, wali_kelas_nama, ruang_id, ruang_nama, jumlah_siswa, academic_period_id) 
	      VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := r.DB.ExecContext(ctx, q, c.ID, c.Nama, c.Tingkat, c.Kurikulum, c.JenisRombel,
		c.ProgramKeahlianID, c.WaliKelasID, c.WaliKelasNama,
		c.RuangID, c.RuangNama, c.JumlahSiswa, c.AcademicPeriodID)
	return err
}

func (r *ClassDB) Update(ctx context.Context, c *domain.Class) error {
	q := `UPDATE classes SET nama=?, tingkat=?, kurikulum=?, jenis_rombel=?, jurusan_id=?, 
	      wali_kelas_id=?, wali_kelas_nama=?, ruang_id=?, ruang_nama=?, updated_at=CURRENT_TIMESTAMP 
	      WHERE id=?`
	_, err := r.DB.ExecContext(ctx, q, c.Nama, c.Tingkat, c.Kurikulum, c.JenisRombel,
		c.ProgramKeahlianID, c.WaliKelasID, c.WaliKelasNama,
		c.RuangID, c.RuangNama, c.ID)
	return err
}

func (r *ClassDB) Delete(ctx context.Context, id string) error {
	_, err := r.DB.ExecContext(ctx, `DELETE FROM classes WHERE id = ?`, id)
	return err
}

func (r *ClassDB) GetAllByPeriod(ctx context.Context, periodID string) ([]domain.Class, error) {
	return r.ListByPeriodID(ctx, periodID)
}
