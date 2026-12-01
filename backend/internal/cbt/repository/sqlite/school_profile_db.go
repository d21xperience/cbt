// internal/cbt/repository/sqlite/school_profile_db.go
// BCR-2: Repository SchoolProfile (SQLite, per-tenant).
package sqlite

import (
	"context"
	"database/sql"

	"cbt-engine-service/internal/cbt/domain"
)

// SchoolProfileDB — akses tabel `school_profile` (1 row per tenant).
type SchoolProfileDB struct {
	DB *sql.DB
}

func NewSchoolProfileDB(db *sql.DB) *SchoolProfileDB {
	return &SchoolProfileDB{DB: db}
}

// Get — baca singleton row. Auto-init kalau belum ada (resilient).
func (r *SchoolProfileDB) Get(ctx context.Context) (*domain.SchoolProfile, error) {
	q := `SELECT nss, kode_sekolah, alamat_jalan, alamat_desa, alamat_kecamatan,
	             alamat_kabupaten, alamat_provinsi, alamat_kode_pos, telp, email,
	             website, kepala_sekolah_nama, kepala_sekolah_nip, logo_url, updated_at
	      FROM school_profile WHERE id = 'singleton' LIMIT 1`
	row := r.DB.QueryRowContext(ctx, q)

	var p domain.SchoolProfile
	var upd sql.NullString
	err := row.Scan(
		&p.NSS, &p.KodeSekolah, &p.AlamatJalan, &p.AlamatDesa, &p.AlamatKecamatan,
		&p.AlamatKabupaten, &p.AlamatProvinsi, &p.AlamatKodePos, &p.Telp, &p.Email,
		&p.Website, &p.KepalaSekolahNama, &p.KepalaSekolahNIP, &p.LogoURL, &upd,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			// auto-init singleton (idempotent), lalu lanjut ambil jurusan di bawah
			if _, insErr := r.DB.ExecContext(ctx,
				`INSERT OR IGNORE INTO school_profile (id) VALUES ('singleton')`); insErr != nil {
				return nil, insErr
			}
		} else {
			return nil, err
		}
	}

	// Selalu inisialisasi slice kosong agar JSON output berupa [] (bukan null)
	p.Jurusan = []string{}
	p.JurusanLengkap = []domain.JurusanDetail{}

	rows, err := r.DB.QueryContext(ctx,
		`SELECT program_keahlian_id, kode_program_keahlian, nama_program_keahlian,
		        bidang_keahlian_id, nama_bidang_keahlian
		 FROM jurusan ORDER BY rowid ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var j domain.JurusanDetail
		// FIX BUG: scan field ke-4 = BidangKeahlianID (bukan NamaBidangKeahlian)
		if err := rows.Scan(
			&j.ProgramKeahlianID,
			&j.KodeProgramKeahlian,
			&j.NamaProgramKeahlian,
			&j.BidangKeahlianID,
			&j.NamaBidangKeahlian,
		); err != nil {
			return nil, err
		}
		p.JurusanLengkap = append(p.JurusanLengkap, j)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &p, nil
}

// ListJurusan — ambil semua baris tabel `jurusan` untuk dropdown (Mata Pelajaran, dll).
func (r *SchoolProfileDB) ListJurusan(ctx context.Context) ([]domain.JurusanDetail, error) {
	q := `SELECT program_keahlian_id, kode_program_keahlian, nama_program_keahlian,
	             bidang_keahlian_id, nama_bidang_keahlian
	      FROM jurusan ORDER BY nama_program_keahlian ASC`
	rows, err := r.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.JurusanDetail
	for rows.Next() {
		var j domain.JurusanDetail
		if err := rows.Scan(
			&j.ProgramKeahlianID,
			&j.KodeProgramKeahlian,
			&j.NamaProgramKeahlian,
			&j.BidangKeahlianID,
			&j.NamaBidangKeahlian,
		); err != nil {
			return nil, err
		}
		list = append(list, j)
	}
	return list, rows.Err()
}

// UpsertJurusanLengkap menyimpan data lengkap jurusan ke tenant DB
func (r *SchoolProfileDB) UpsertJurusanLengkap(ctx context.Context, details []domain.JurusanDetail) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Hapus data lama
	if _, err := tx.ExecContext(ctx, "DELETE FROM jurusan"); err != nil {
		return err
	}
	// Insert data baru
	for _, d := range details {
		if d.ProgramKeahlianID == "" {
			continue
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO jurusan (program_keahlian_id, kode_program_keahlian, nama_program_keahlian, bidang_keahlian_id, nama_bidang_keahlian)
			VALUES (?, ?, ?, ?, ?)
		`, d.ProgramKeahlianID, d.KodeProgramKeahlian, d.NamaProgramKeahlian, d.BidangKeahlianID, d.NamaBidangKeahlian)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *SchoolProfileDB) Upsert(ctx context.Context, p *domain.SchoolProfile) error {
	q := `INSERT INTO school_profile (
	          id, nss, kode_sekolah, alamat_jalan, alamat_desa, alamat_kecamatan,
	          alamat_kabupaten, alamat_provinsi, alamat_kode_pos, telp, email,
	          website, kepala_sekolah_nama, kepala_sekolah_nip, logo_url, updated_at
	      ) VALUES ('singleton', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
	      ON CONFLICT(id) DO UPDATE SET
	          nss                 = excluded.nss,
	          kode_sekolah        = excluded.kode_sekolah,
	          alamat_jalan        = excluded.alamat_jalan,
	          alamat_desa         = excluded.alamat_desa,
	          alamat_kecamatan    = excluded.alamat_kecamatan,
	          alamat_kabupaten    = excluded.alamat_kabupaten,
	          alamat_provinsi     = excluded.alamat_provinsi,
	          alamat_kode_pos     = excluded.alamat_kode_pos,
	          telp                = excluded.telp,
	          email               = excluded.email,
	          website             = excluded.website,
	          kepala_sekolah_nama = excluded.kepala_sekolah_nama,
	          kepala_sekolah_nip  = excluded.kepala_sekolah_nip,
	          logo_url            = excluded.logo_url,
	          updated_at          = CURRENT_TIMESTAMP`
	_, err := r.DB.ExecContext(ctx, q,
		p.NSS, p.KodeSekolah, p.AlamatJalan, p.AlamatDesa, p.AlamatKecamatan,
		p.AlamatKabupaten, p.AlamatProvinsi, p.AlamatKodePos, p.Telp, p.Email,
		p.Website, p.KepalaSekolahNama, p.KepalaSekolahNIP, p.LogoURL,
	)
	return err
}
