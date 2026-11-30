package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"cbt-engine-service/internal/scheduling/domain"
)

var (
	ErrCredentialNotFound = errors.New("credential_not_found")
	ErrCredentialInactive = errors.New("credential_inactive")
	ErrCredentialExpired  = errors.New("credential_expired")
)

type CredentialsDB struct {
	DB *sql.DB
}

func NewCredentialsDB(db *sql.DB) *CredentialsDB {
	return &CredentialsDB{DB: db}
}

func (r *CredentialsDB) FindByUsername(ctx context.Context, username string) (*domain.ParticipantCredential, error) {
	const q = `
		SELECT nis, username, 
		       password_enc, password_iv, 
		       password_uts_enc, password_uts_iv, 
		       password_uh_enc, password_uh_iv, 
		       password_sim_enc, password_sim_iv, 
		       is_active, valid_until, generated_at, generated_by
		FROM participant_credentials
		WHERE username = ? LIMIT 1`
	row := r.DB.QueryRowContext(ctx, q, username)

	var c domain.ParticipantCredential
	var isActive int
	var validUntil sql.NullString
	var generatedBy sql.NullString
	var generatedAt string

	err := row.Scan(
		&c.NIS,
		&c.Username,
		&c.PasswordEnc, &c.PasswordIV,
		&c.PasswordUTSEnc, &c.PasswordUTSIV,
		&c.PasswordUHEnc, &c.PasswordUHIV,
		&c.PasswordSIMEnc, &c.PasswordSIMIV,
		&isActive, &validUntil, &generatedAt, &generatedBy)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	c.IsActive = isActive == 1
	if validUntil.Valid && validUntil.String != "" {
		t, _ := time.Parse(time.RFC3339, validUntil.String)
		c.ValidUntil = &t
	}
	if generatedBy.Valid {
		c.GeneratedBy = generatedBy.String
	}
	if t, err := time.Parse(time.RFC3339, generatedAt); err == nil {
		c.GeneratedAt = t
	}
	return &c, nil
}

func (r *CredentialsDB) Upsert(ctx context.Context, c *domain.ParticipantCredential) error {
	// 🛑 FIX: Tambahkan tenant_id ke dalam INSERT
	const q = `
		INSERT INTO participant_credentials (
			tenant_id,
			nis,
			username,
			password_enc,
			password_iv,
			password_uts_enc,
			password_uts_iv,
			password_uh_enc,
			password_uh_iv,
			password_sim_enc,
			password_sim_iv,
			is_active,
			valid_until,
			generated_by,
			generated_at
		)
		VALUES (
			COALESCE((SELECT value FROM tenant_settings WHERE key = 'tenant_id'), 'default-tenant'),
			?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP
		)
		ON CONFLICT(nis) DO UPDATE SET
			tenant_id        = excluded.tenant_id,
			username         = excluded.username,
			password_enc     = COALESCE(excluded.password_enc, participant_credentials.password_enc),
			password_iv      = COALESCE(excluded.password_iv, participant_credentials.password_iv),
			password_uts_enc = COALESCE(excluded.password_uts_enc, participant_credentials.password_uts_enc),
			password_uts_iv  = COALESCE(excluded.password_uts_iv, participant_credentials.password_uts_iv),
			password_uh_enc  = COALESCE(excluded.password_uh_enc, participant_credentials.password_uh_enc),
			password_uh_iv   = COALESCE(excluded.password_uh_iv, participant_credentials.password_uh_iv),
			password_sim_enc = COALESCE(excluded.password_sim_enc, participant_credentials.password_sim_enc),
			password_sim_iv  = COALESCE(excluded.password_sim_iv, participant_credentials.password_sim_iv),
			is_active        = excluded.is_active,
			valid_until      = COALESCE(excluded.valid_until, participant_credentials.valid_until),
			generated_by     = excluded.generated_by,
			generated_at     = CURRENT_TIMESTAMP`

	var validUntil any
	if c.ValidUntil != nil {
		validUntil = c.ValidUntil.UTC().Format(time.RFC3339)
	}

	_, err := r.DB.ExecContext(ctx, q,
		c.NIS,
		c.Username,
		c.PasswordEnc,
		c.PasswordIV,
		c.PasswordUTSEnc,
		c.PasswordUTSIV,
		c.PasswordUHEnc,
		c.PasswordUHIV,
		c.PasswordSIMEnc,
		c.PasswordSIMIV,
		boolToInt(c.IsActive),
		validUntil,
		c.GeneratedBy,
	)
	return err
}

// ListByExamID — ambil semua credential untuk peserta di exam tertentu
func (r *CredentialsDB) ListByExamID(ctx context.Context, examID string) ([]domain.ParticipantCredential, error) {
	const q = `
		SELECT pc.nis, pc.username, 
		       pc.password_enc, pc.password_iv,
		       pc.password_uts_enc, pc.password_uts_iv,
		       pc.password_uh_enc, pc.password_uh_iv,
		       pc.password_sim_enc, pc.password_sim_iv,
		       pc.is_active, pc.valid_until, pc.generated_at, pc.generated_by
		FROM participant_credentials pc
		JOIN eligible_participants ep ON ep.nis = pc.nis
		WHERE ep.pembelajaran_id = ?
		GROUP BY pc.nis`

	rows, err := r.DB.QueryContext(ctx, q, examID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.ParticipantCredential
	for rows.Next() {
		var c domain.ParticipantCredential
		var isActive int
		var validUntil, generatedBy, generatedAt sql.NullString

		if err := rows.Scan(
			&c.NIS,
			&c.Username,
			&c.PasswordEnc, &c.PasswordIV,
			&c.PasswordUTSEnc, &c.PasswordUTSIV,
			&c.PasswordUHEnc, &c.PasswordUHIV,
			&c.PasswordSIMEnc, &c.PasswordSIMIV,
			&isActive, &validUntil, &generatedAt, &generatedBy); err != nil {
			return nil, err
		}
		c.IsActive = isActive == 1
		if validUntil.Valid && validUntil.String != "" {
			t, _ := time.Parse(time.RFC3339, validUntil.String)
			c.ValidUntil = &t
		}
		if generatedBy.Valid {
			c.GeneratedBy = generatedBy.String
		}
		if generatedAt.Valid {
			if t, err := time.Parse(time.RFC3339, generatedAt.String); err == nil {
				c.GeneratedAt = t
			}
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ExistsNIS — cek apakah credential sudah ada
func (r *CredentialsDB) ExistsNIS(ctx context.Context, nis string) (bool, error) {
	var n int
	err := r.DB.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM participant_credentials WHERE nis = ?`, nis).Scan(&n)
	return n > 0, err
}

// DeleteByNIS — hapus credential
func (r *CredentialsDB) DeleteByNIS(ctx context.Context, nis string) error {
	_, err := r.DB.ExecContext(ctx,
		`DELETE FROM participant_credentials WHERE nis = ?`, nis)
	return err
}

// GetEligibleExamsByNIS — return participant_id (UUID) + exam_ids + nama
func (r *CredentialsDB) GetEligibleExamsByNIS(ctx context.Context, nis string) (
	participantID string, exams []string, name string, rombel string, err error,
) {
	const q = `
		SELECT participant_id, pembelajaran_id, name, COALESCE(rombel_name, '')
		FROM eligible_participants
		WHERE nis = ?
		ORDER BY pembelajaran_id ASC`

	rows, err := r.DB.QueryContext(ctx, q, nis)
	if err != nil {
		return "", nil, "", "", err
	}
	defer rows.Close()

	first := true
	for rows.Next() {
		var pid, examID, nm, rb string
		if err := rows.Scan(&pid, &examID, &nm, &rb); err != nil {
			return "", nil, "", "", err
		}
		exams = append(exams, examID)
		if first {
			participantID = pid
			name = nm
			rombel = rb
			first = false
		}
	}
	return participantID, exams, name, rombel, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (r *CredentialsDB) ListNISByExam(ctx context.Context, examID string) ([]string, error) {
	const q = `SELECT DISTINCT nis FROM eligible_participants WHERE pembelajaran_id = ? AND nis != ''`
	rows, err := r.DB.QueryContext(ctx, q, examID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
