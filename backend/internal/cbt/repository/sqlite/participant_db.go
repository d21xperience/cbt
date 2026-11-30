package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"
)

// ParticipantDB menangani query khusus untuk Manajemen Ujian (Data Peserta)
type ParticipantDB struct {
	DB *sql.DB
}

func NewParticipantDB(db *sql.DB) *ParticipantDB {
	return &ParticipantDB{DB: db}
}

// ParticipantView adalah DTO untuk response UI Data Peserta
type ParticipantView struct {
	ID           string `json:"id"`
	NIS          string `json:"nis"`
	NISN         string `json:"nisn"`
	Nama         string `json:"nama"`
	JenisKelamin string `json:"jenis_kelamin"`
	KelasID      string `json:"kelas_id"`
	KelasNama    string `json:"kelas_nama"`
	Username     string `json:"username"`
	IsActive     bool   `json:"is_active"`
}

// GetParticipants mengambil data siswa yang terdaftar di kelas pada periode tertentu
func (r *ParticipantDB) GetParticipants(ctx context.Context, periodID string) ([]ParticipantView, error) {
	query := `
		SELECT 
			s.id, s.nis, COALESCE(s.nisn, ''), s.nama, s.jenis_kelamin,
			COALESCE(cm.class_id, ''), COALESCE(c.nama, ''),
			COALESCE(pc.username, s.nisn), COALESCE(pc.is_active, 0)
		FROM siswa s
		INNER JOIN class_members cm ON cm.siswa_id = s.id AND cm.is_active = 1
		LEFT JOIN classes c ON c.id = cm.class_id
		LEFT JOIN participant_credentials pc ON pc.nisn = s.nisn
		WHERE cm.academic_period_id = ?
		ORDER BY c.nama ASC, s.nama ASC
	`
	rows, err := r.DB.QueryContext(ctx, query, periodID)
	if err != nil {
		return nil, fmt.Errorf("gagal query participants: %w", err)
	}
	defer rows.Close()

	var list []ParticipantView
	for rows.Next() {
		var p ParticipantView
		var isActive int
		if err := rows.Scan(&p.ID, &p.NIS, &p.NISN, &p.Nama, &p.JenisKelamin,
			&p.KelasID, &p.KelasNama, &p.Username, &isActive); err != nil {
			return nil, err
		}
		p.IsActive = isActive == 1
		list = append(list, p)
	}
	return list, rows.Err()
}

// GetExamMode membaca status mode ujian dari tenant_settings
func (r *ParticipantDB) GetExamMode(ctx context.Context) (string, error) {
	var mode string
	err := r.DB.QueryRowContext(ctx, `SELECT value FROM tenant_settings WHERE key = 'exam_mode'`).Scan(&mode)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return mode, err
}

// ToggleExamModeAndReset menjalankan transaksi reset data jika mode ujian dinyalakan
// PATCH: Tambahkan parameter periodID
func (r *ParticipantDB) ToggleExamModeAndReset(ctx context.Context, mode string, periodID string, encryptedCreds []EncryptedCredential, reset bool) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 1. Update / Insert status mode
	_, err = tx.ExecContext(ctx, `
		INSERT INTO tenant_settings (key, value, updated_at) 
		VALUES ('exam_mode', ?, CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=CURRENT_TIMESTAMP
	`, mode)
	if err != nil {
		return fmt.Errorf("gagal update exam_mode: %w", err)
	}

	// Jika mode dimatikan (string kosong), stop di sini. Tidak perlu reset data.
	if mode == "" {
		return tx.Commit()
	}

	// --- LOGIKA GENERATE EXAM SCHEDULES ---
	var jenisUjianID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM exam_types WHERE kode = ? LIMIT 1`, mode).Scan(&jenisUjianID)
	if err != nil {
		return fmt.Errorf("gagal menemukan jenis ujian untuk mode %s: %w", mode, err)
	}

	// Hapus jadwal ujian lama untuk periode & jenis ujian ini agar tidak duplikat
	_, err = tx.ExecContext(ctx, `DELETE FROM exam_schedules WHERE academic_period_id = ? AND jenis_ujian_id = ?`, periodID, jenisUjianID)
	if err != nil {
		return fmt.Errorf("gagal membersihkan exam_schedules lama: %w", err)
	}

	// Ambil semua mata pelajaran beserta tingkatnya
	rows, err := tx.QueryContext(ctx, `SELECT id, tingkat FROM subjects`)
	if err != nil {
		return fmt.Errorf("gagal query subjects: %w", err)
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
			return fmt.Errorf("gagal scan subject: %w", err)
		}
		subjects = append(subjects, s)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("gagal iterasi subjects: %w", err)
	}

	// Insert jadwal baru ke exam_schedules
	for _, s := range subjects {
		esID := uuid.NewString()
		_, err = tx.ExecContext(ctx, `
			INSERT INTO exam_schedules 
				(id, subject_id, tingkat, jenis_ujian_id, tanggal, jam_mulai, durasi_menit, academic_period_id, status, created_at, updated_at) 
			VALUES 
				(?, ?, ?, ?, '', '', 90, ?, 'DRAFT', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		`, esID, s.ID, s.Tingkat, jenisUjianID, periodID)
		if err != nil {
			return fmt.Errorf("gagal insert exam_schedule untuk subject %s: %w", s.ID, err)
		}
	}
	// --- END LOGIKA GENERATE EXAM SCHEDULES ---

	// 2. Jika reset true, perbarui password spesifik & reset sesi
	if reset {
		// Hapus sesi ujian yang ada (Reset)
		_, err = tx.ExecContext(ctx, `DELETE FROM participant_sessions`)
		if err != nil {
			return fmt.Errorf("gagal reset participant_sessions: %w", err)
		}

		// Update password berdasarkan mode
		for _, cred := range encryptedCreds {
			var query string
			switch mode {
			case "UTS":
				query = `UPDATE participant_credentials SET password_uts_enc=?, password_uts_iv=?, qr_token=? WHERE nisn=?`
			case "UH":
				query = `UPDATE participant_credentials SET password_uh_enc=?, password_uh_iv=?, qr_token=? WHERE nisn=?`
			case "SIM":
				query = `UPDATE participant_credentials SET password_sim_enc=?, password_sim_iv=?, qr_token=? WHERE nisn=?`
			default: // UAS
				query = `UPDATE participant_credentials SET password_enc=?, password_iv=?, qr_token=? WHERE nisn=?`
			}
			_, err = tx.ExecContext(ctx, query, cred.EncryptedPass, cred.IV, cred.QrToken, cred.NISN)
			if err != nil {
				return fmt.Errorf("gagal update password untuk %s: %w", cred.NISN, err)
			}
		}
	}

	return tx.Commit()
}

// Struct helper untuk passing data dari Usecase ke Repo
type EncryptedCredential struct {
	NISN          string
	Username      string
	EncryptedPass []byte
	IV            []byte
	TenantID      string // UUID tenant (bukan 'default')
	QrToken       string // QR token baru (regenerate massal)
}

// UpdateParticipantPassword digunakan untuk Reset Password manual (tombol ikon refresh di UI)
func (r *ParticipantDB) UpdateParticipantPassword(ctx context.Context, nisn string, encPass []byte, iv []byte) error {
	_, err := r.DB.ExecContext(ctx, `
		UPDATE participant_credentials 
		SET password_enc = ?, password_iv = ?, generated_at = CURRENT_TIMESTAMP 
		WHERE nisn = ?
	`, encPass, iv, nisn)
	return err
}

// examCardRow adalah struct internal untuk scanning hasil JOIN
type examCardRow struct {
	StudentID         string
	StudentNIS        string
	NISN              string
	StudentName       string
	ClassID           string
	ClassNama         string
	Username          string
	PasswordEnc       []byte
	PasswordIV        []byte
	QrToken           string
	DeviceFingerprint string
	IsRevoked         int
	IsBlocked         int
	Reason            string

	PasswordUTSEnc []byte
	PasswordUTSIV  []byte
	PasswordUHEnc  []byte
	PasswordUHIV   []byte
	PasswordSIMEnc []byte
	PasswordSIMIV  []byte
}

// GetExamCards mengambil data siswa + kredensial + status payment gate untuk cetak kartu
// func (r *ParticipantDB) GetExamCards(ctx context.Context, periodID, search, classID string) ([]examCardRow, error) {
// 	query := `
// 		SELECT
// 			s.id,
// 			s.nis,
// 			COALESCE(s.nisn, '') AS nisn,
// 			s.nama,
// 			COALESCE(c.id, '') AS class_id,
// 			COALESCE(c.nama, '') AS class_nama,
// 			COALESCE(NULLIF(s.nis, ''), NULLIF(s.nisn, ''), pc.username) AS username,
// 			COALESCE(pc.password_enc, '') AS password_enc,
// 			COALESCE(pc.password_iv, '') AS password_iv,
// 			COALESCE(pc.password_uts_enc, '') AS password_uts_enc,
// 			COALESCE(pc.password_uts_iv, '') AS password_uts_iv,
// 			COALESCE(pc.password_uh_enc, '') AS password_uh_enc,
// 			COALESCE(pc.password_uh_iv, '') AS password_uh_iv,
// 			COALESCE(pc.password_sim_enc, '') AS password_sim_enc,
// 			COALESCE(pc.password_sim_iv, '') AS password_sim_iv,
// 			COALESCE(pc.qr_token, '') AS qr_token,
// 			COALESCE(pc.device_fingerprint, '') AS device_fingerprint,
// 			COALESCE(pc.is_revoked, 0) AS is_revoked,
// 			COALESCE(pg.is_blocked, 0) AS is_blocked,
// 			COALESCE(pg.reason, '') AS reason
// 		FROM siswa s
// 		INNER JOIN class_members cm ON cm.siswa_id = s.id AND cm.academic_period_id = ?
// 		LEFT JOIN classes c ON c.id = cm.class_id
// 		LEFT JOIN participant_credentials pc ON pc.nisn = NULLIF(s.nisn, '') AND pc.is_active = 1
// 		LEFT JOIN payment_gates pg ON pg.nisn = NULLIF(s.nisn, '')
// 		WHERE 1=1
// 	`
// 	args := []any{periodID}

// 	if classID != "" {
// 		query += ` AND cm.class_id = ?`
// 		args = append(args, classID)
// 	}

// 	if search != "" {
// 		query += ` AND (s.nama LIKE ? OR s.nis LIKE ? OR s.nisn LIKE ?)`
// 		like := "%" + search + "%"
// 		args = append(args, like, like, like)
// 	}
// 	query += ` ORDER BY class_nama ASC, s.nama ASC`

// 	rows, err := r.DB.QueryContext(ctx, query, args...)
// 	if err != nil {
// 		return nil, fmt.Errorf("gagal query exam cards: %w", err)
// 	}
// 	defer rows.Close()

// 	list := make([]examCardRow, 0)
// 	for rows.Next() {
// 		var row examCardRow
// 		if err := rows.Scan(
// 			&row.StudentID, &row.StudentNIS, &row.NISN, &row.StudentName,
// 			&row.ClassID, &row.ClassNama, &row.Username,
// 			&row.PasswordEnc, &row.PasswordIV,
// 			&row.PasswordUTSEnc, &row.PasswordUTSIV,
// 			&row.PasswordUHEnc, &row.PasswordUHIV,
// 			&row.PasswordSIMEnc, &row.PasswordSIMIV,
// 			&row.QrToken, &row.DeviceFingerprint, &row.IsRevoked,
// 			&row.IsBlocked, &row.Reason,
// 		); err != nil {
// 			return nil, fmt.Errorf("gagal scan row exam card: %w", err)
// 		}
// 		list = append(list, row)
// 	}

// 	if err := rows.Err(); err != nil {
// 		return nil, fmt.Errorf("error iterasi rows exam cards: %w", err)
// 	}

//		return list, nil
//	}
func (r *ParticipantDB) GetExamCards(ctx context.Context, periodID, search, classID string) ([]examCardRow, error) {
	query := `
		SELECT
			s.id,
			s.nis,
			COALESCE(s.nisn, '') AS nisn,
			s.nama,
			COALESCE(c.id, '') AS class_id,
			COALESCE(c.nama, '') AS class_nama,
			COALESCE(NULLIF(s.nis, ''), NULLIF(s.nisn, ''), pc.username) AS username,
			COALESCE(pc.password_enc, '') AS password_enc,
			COALESCE(pc.password_iv, '') AS password_iv,
			COALESCE(pc.password_uts_enc, '') AS password_uts_enc,
			COALESCE(pc.password_uts_iv, '') AS password_uts_iv,
			COALESCE(pc.password_uh_enc, '') AS password_uh_enc,
			COALESCE(pc.password_uh_iv, '') AS password_uh_iv,
			COALESCE(pc.password_sim_enc, '') AS password_sim_enc,
			COALESCE(pc.password_sim_iv, '') AS password_sim_iv,
			COALESCE(pc.qr_token, '') AS qr_token,
			COALESCE(pc.device_fingerprint, '') AS device_fingerprint,
			COALESCE(pc.is_revoked, 0) AS is_revoked,
			COALESCE(pg.is_blocked, 0) AS is_blocked,
			COALESCE(pg.reason, '') AS reason
		FROM siswa s
		INNER JOIN class_members cm ON cm.siswa_id = s.id AND cm.academic_period_id = ?
		LEFT JOIN classes c ON c.id = cm.class_id
		LEFT JOIN participant_credentials pc ON pc.nis = NULLIF(s.nis, '') AND pc.is_active = 1
		LEFT JOIN payment_gates pg ON pg.nisn = NULLIF(s.nisn, '')
		WHERE 1=1
	`

	args := []any{periodID}

	if classID != "" {
		query += ` AND cm.class_id = ?`
		args = append(args, classID)
	}

	if search != "" {
		query += ` AND (s.nama LIKE ? OR s.nis LIKE ? OR s.nisn LIKE ?)`
		like := "%" + search + "%"
		args = append(args, like, like, like)
	}

	query += ` ORDER BY class_nama ASC, s.nama ASC`

	rows, err := r.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("gagal query exam cards: %w", err)
	}
	defer rows.Close()

	list := make([]examCardRow, 0)
	for rows.Next() {
		var row examCardRow
		if err := rows.Scan(
			&row.StudentID,
			&row.StudentNIS,
			&row.NISN,
			&row.StudentName,
			&row.ClassID,
			&row.ClassNama,
			&row.Username,
			&row.PasswordEnc,
			&row.PasswordIV,
			&row.PasswordUTSEnc,
			&row.PasswordUTSIV,
			&row.PasswordUHEnc,
			&row.PasswordUHIV,
			&row.PasswordSIMEnc,
			&row.PasswordSIMIV,
			&row.QrToken,
			&row.DeviceFingerprint,
			&row.IsRevoked,
			&row.IsBlocked,
			&row.Reason,
		); err != nil {
			return nil, fmt.Errorf("gagal scan row exam card: %w", err)
		}
		list = append(list, row)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterasi rows exam cards: %w", err)
	}

	return list, nil
}

// GetSetting mengambil nilai setting berdasarkan key
func (r *ParticipantDB) GetSetting(ctx context.Context, key string) (string, error) {
	var value string
	err := r.DB.QueryRowContext(ctx, `SELECT value FROM tenant_settings WHERE key = ?`, key).Scan(&value)
	return value, err
}

// SetSetting menyimpan atau memperbarui nilai setting
func (r *ParticipantDB) SetSetting(ctx context.Context, key, value string) error {
	_, err := r.DB.ExecContext(ctx, `
		INSERT INTO tenant_settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP
	`, key, value)
	return err
}
