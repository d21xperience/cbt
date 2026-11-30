package sqlite

import (
	"cbt-engine-service/internal/cbt/domain"
	"context"
	"database/sql"
)

type ExamTypeDB struct{ DB *sql.DB }

func NewExamTypeDB(db *sql.DB) *ExamTypeDB { return &ExamTypeDB{DB: db} }

func (r *ExamTypeDB) List(ctx context.Context) ([]domain.ExamType, error) {
	q := `SELECT id, kode, nama, COALESCE(deskripsi,''), is_active FROM exam_types ORDER BY kode ASC`
	rows, err := r.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []domain.ExamType
	for rows.Next() {
		var e domain.ExamType
		rows.Scan(&e.ID, &e.Kode, &e.Nama, &e.Deskripsi, &e.IsActive)
		list = append(list, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err // sesuaikan nilai return dengan signature fungsi masing-masing
	}
	return list, nil
}

func (r *ExamTypeDB) GetByID(ctx context.Context, id string) (*domain.ExamType, error) {
	var e domain.ExamType
	err := r.DB.QueryRowContext(ctx, `SELECT id, kode, nama, COALESCE(deskripsi,'') FROM exam_types WHERE id = ?`, id).Scan(&e.ID, &e.Kode, &e.Nama, &e.Deskripsi)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &e, err
}

func (r *ExamTypeDB) ExistsKode(ctx context.Context, kode string, excludeID string) (bool, error) {
	var count int
	err := r.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM exam_types WHERE LOWER(kode) = LOWER(?) AND id != ?`, kode, excludeID).Scan(&count)
	return count > 0, err
}

func (r *ExamTypeDB) Create(ctx context.Context, e *domain.ExamType) error {
	_, err := r.DB.ExecContext(ctx, `INSERT INTO exam_types (id, kode, nama, deskripsi) VALUES (?, ?, ?, ?)`, e.ID, e.Kode, e.Nama, e.Deskripsi)
	return err
}

func (r *ExamTypeDB) Update(ctx context.Context, e *domain.ExamType) error {
	_, err := r.DB.ExecContext(ctx, `UPDATE exam_types SET kode=?, nama=?, deskripsi=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, e.Kode, e.Nama, e.Deskripsi, e.ID)
	return err
}

func (r *ExamTypeDB) Delete(ctx context.Context, id string) error {
	_, err := r.DB.ExecContext(ctx, `DELETE FROM exam_types WHERE id = ?`, id)
	return err
}

func (r *ExamTypeDB) GetActive(ctx context.Context) (*domain.ExamType, error) {
	q := `SELECT id, kode, nama, COALESCE(deskripsi,''),is_active FROM exam_types WHERE is_active = 1 LIMIT 1`
	var p domain.ExamType
	var active int
	err := r.DB.QueryRowContext(ctx, q).Scan(&p.ID, &p.Kode, &p.Nama, &p.Deskripsi, &active)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.IsActive = active == 1
	return &p, nil
}
func (r *ExamTypeDB) SetActive(ctx context.Context, id string) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `UPDATE exam_types SET is_active = 0`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE exam_types SET is_active = 1 WHERE id = ?`, id)
	if err != nil {
		return err
	}
	return tx.Commit()
}
