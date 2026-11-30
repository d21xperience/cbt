package usecase

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	cbtDomain "cbt-engine-service/internal/cbt/domain"
	cbtRepo "cbt-engine-service/internal/cbt/repository/sqlite"
	"cbt-engine-service/internal/crypto"
	schedDomain "cbt-engine-service/internal/scheduling/domain"
	schedRepo "cbt-engine-service/internal/scheduling/repository"

	"github.com/google/uuid"
)

var ErrNoActiveExamType = errors.New("tidak ada mode ujian yang aktif")

type SiswaUseCase struct {
	siswaDB         *cbtRepo.SiswaDB
	credDB          *schedRepo.CredentialsDB
	cipher          *crypto.Cipher
	examTypeUseCase *ExamTypeUseCase
}

func NewSiswaUseCase(
	siswaDB *cbtRepo.SiswaDB,
	credDB *schedRepo.CredentialsDB,
	cipher *crypto.Cipher,
	examTypeUC *ExamTypeUseCase,
) *SiswaUseCase {
	return &SiswaUseCase{siswaDB: siswaDB, credDB: credDB, cipher: cipher, examTypeUseCase: examTypeUC}
}

func (uc *SiswaUseCase) List(ctx context.Context, f cbtDomain.SiswaFilter) ([]cbtDomain.Siswa, error) {
	// 🛑 FIX: Jika examMode kosong (misal dari Incognito), ambil dari DB
	if f.ExamMode == "" {
		f.ExamMode = uc.siswaDB.GetActiveExamMode(ctx)
	}

	list, err := uc.siswaDB.List(ctx, f)
	if err != nil {
		return nil, err
	}
	for i := range list {
		uc.attachPassword(ctx, &list[i], f.ExamMode)
	}
	return list, nil
}

func (uc *SiswaUseCase) GetByID(ctx context.Context, id string) (*cbtDomain.Siswa, error) {
	s, err := uc.siswaDB.GetByID(ctx, id)
	if err != nil || s == nil {
		return s, err
	}
	uc.attachPassword(ctx, s, "") // Default UAS
	return s, nil
}

func (uc *SiswaUseCase) Create(ctx context.Context, req cbtDomain.Siswa) (*cbtDomain.Siswa, string, error) {
	if req.NIS == "" || req.Nama == "" {
		return nil, "", cbtDomain.ErrSiswaInvalidInput
	}
	if ok, _ := uc.siswaDB.ExistsNIS(ctx, req.NIS); ok {
		return nil, "", cbtDomain.ErrSiswaNISDuplicated
	}
	if req.JenisKelamin == "" {
		req.JenisKelamin = "L"
	}
	req.ID = uuid.NewString()

	if err := uc.siswaDB.Create(ctx, &req); err != nil {
		return nil, "", err
	}

	plainCred := ""
	if req.NIS != "" {
		cred, credErr := uc.generateCredential(ctx, req.NIS)
		if credErr != nil {
			log.Printf("[SiswaUseCase.Create] generateCredential failed for nis=%s: %v", req.NIS, credErr)
		} else {
			plainCred = cred
			req.ExamPassword = cred
		}
	}

	return &req, plainCred, nil
}

func (uc *SiswaUseCase) BulkCreate(ctx context.Context, list []cbtDomain.Siswa) (int, error) {
	return uc.siswaDB.BulkCreate(ctx, list)
}

func (uc *SiswaUseCase) Update(ctx context.Context, id string, req cbtDomain.Siswa) (*cbtDomain.Siswa, error) {
	existing, err := uc.siswaDB.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, cbtDomain.ErrSiswaNotFound
	}

	req.NIS = strings.TrimSpace(req.NIS)
	if req.NIS != "" && req.NIS != existing.NIS {
		if ok, _ := uc.siswaDB.ExistsNIS(ctx, req.NIS); ok {
			return nil, cbtDomain.ErrSiswaNISDuplicated
		}
	}
	
	if req.NIS != "" { existing.NIS = req.NIS }
	if req.Nama != "" { existing.Nama = req.Nama }
	if req.JenisKelamin != "" { existing.JenisKelamin = req.JenisKelamin }
	if req.TanggalLahir != "" { existing.TanggalLahir = req.TanggalLahir }
	if req.KelasID != "" { existing.KelasID = req.KelasID }
	if req.KelasNama != "" { existing.KelasNama = req.KelasNama }
	if req.PhotoURL != nil { existing.PhotoURL = req.PhotoURL }

	if err := uc.siswaDB.Update(ctx, existing); err != nil {
		return nil, err
	}
	uc.attachPassword(ctx, existing, "")
	return existing, nil
}

func (uc *SiswaUseCase) Delete(ctx context.Context, id string) error {
	s, err := uc.siswaDB.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if s == nil {
		return cbtDomain.ErrSiswaNotFound
	}
	if s.NIS != "" {
		_ = uc.credDB.DeleteByNIS(ctx, s.NIS)
	}
	return uc.siswaDB.Delete(ctx, id)
}

func (uc *SiswaUseCase) ResetPassword(ctx context.Context, id string) (string, error) {
	s, err := uc.siswaDB.GetByID(ctx, id)
	if err != nil {
		return "", err
	}
	if s == nil {
		return "", cbtDomain.ErrSiswaNotFound
	}
	if s.NIS == "" {
		return "", cbtDomain.ErrSiswaInvalidInput
	}
	return uc.generateCredential(ctx, s.NIS)
}

func (uc *SiswaUseCase) BulkGeneratePasswords(ctx context.Context, periodID string) (int, error) {
	if periodID == "" {
		return 0, errors.New("academic_period_id tidak valid")
	}

	filter := cbtDomain.SiswaFilter{
		AcademicPeriodID: periodID,
		Status:           "AKTIF",
	}
	list, err := uc.siswaDB.List(ctx, filter)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, s := range list {
		if s.NIS == "" { continue }
		
		cred, _ := uc.credDB.FindByUsername(ctx, s.NIS)
		if cred == nil {
			cred = &schedDomain.ParticipantCredential{
				NIS: s.NIS, Username: s.NIS, IsActive: true, GeneratedBy: "system",
			}
		}

		needsUpdate := false

		if len(cred.PasswordEnc) == 0 {
			plain, err := crypto.GenerateRandomPassword(6)
			if err == nil {
				enc, iv, _ := uc.cipher.Encrypt(plain)
				cred.PasswordEnc = enc
				cred.PasswordIV = iv
				needsUpdate = true
			}
		}

		if len(cred.PasswordUTSEnc) == 0 {
			plain, err := crypto.GenerateRandomPassword(6)
			if err == nil {
				enc, iv, _ := uc.cipher.Encrypt(plain)
				cred.PasswordUTSEnc = enc
				cred.PasswordUTSIV = iv
				needsUpdate = true
			}
		}

		if needsUpdate {
			if err := uc.credDB.Upsert(ctx, cred); err == nil {
				count++
			} else {
				log.Printf("[BulkGeneratePasswords] gagal NIS=%s: %v", s.NIS, err)
			}
		}
	}
	return count, nil
}

func (uc *SiswaUseCase) BulkUpdatePassword(ctx context.Context, filter cbtDomain.SiswaFilter, examMode string, plainPassword string) (int, error) {
	list, err := uc.siswaDB.List(ctx, filter)
	if err != nil {
		return 0, err
	}

	enc, iv, err := uc.cipher.Encrypt(plainPassword)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, s := range list {
		if s.NIS == "" { continue }

		cred, _ := uc.credDB.FindByUsername(ctx, s.NIS)
		if cred == nil {
			cred = &schedDomain.ParticipantCredential{
				NIS: s.NIS, Username: s.NIS, IsActive: true, GeneratedBy: "admin",
			}
		}

		switch strings.ToUpper(examMode) {
		case "UH":
			cred.PasswordUHEnc = enc
			cred.PasswordUHIV = iv
		case "SIM":
			cred.PasswordSIMEnc = enc
			cred.PasswordSIMIV = iv
		default:
			return count, errors.New("exam_mode tidak valid untuk input manual (hanya UH atau SIM)")
		}

		if err := uc.credDB.Upsert(ctx, cred); err == nil {
			count++
		} else {
			log.Printf("[BulkUpdatePassword] gagal NIS=%s: %v", s.NIS, err)
		}
	}
	return count, nil
}

func (uc *SiswaUseCase) LoginByNIS(ctx context.Context, nis, password string, examMode string) (*cbtDomain.Siswa, error) {
	// 🛑 FIX: Jika examMode kosong (misal dari Incognito), ambil dari DB
	if examMode == "" {
		examMode = uc.siswaDB.GetActiveExamMode(ctx)
	}

	s, err := uc.siswaDB.GetByNIS(ctx, nis)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, cbtDomain.ErrSiswaNotFound
	}
	if s.NIS == "" {
		return nil, cbtDomain.ErrSiswaInvalidInput
	}

	cred, err := uc.credDB.FindByUsername(ctx, s.NIS)
	if err != nil || cred == nil {
		return nil, cbtDomain.ErrSiswaNotFound
	}
	if !cred.IsActive {
		return nil, cbtDomain.ErrSiswaNotFound
	}

	var enc, iv []byte
	switch strings.ToUpper(examMode) {
	case "UTS":
		enc, iv = cred.PasswordUTSEnc, cred.PasswordUTSIV
	case "UH":
		enc, iv = cred.PasswordUHEnc, cred.PasswordUHIV
	case "SIM":
		enc, iv = cred.PasswordSIMEnc, cred.PasswordSIMIV
	default: // UAS / Kosong
		enc, iv = cred.PasswordEnc, cred.PasswordIV
	}

	if len(enc) == 0 {
		enc, iv = cred.PasswordEnc, cred.PasswordIV
	}

	plain, err := uc.cipher.Decrypt(enc, iv)
	if err != nil || strings.TrimSpace(plain) != strings.TrimSpace(password) {
		return nil, cbtDomain.ErrSiswaNotFound
	}

	uc.attachPassword(ctx, s, examMode)
	return s, nil
}

func (uc *SiswaUseCase) attachPassword(ctx context.Context, s *cbtDomain.Siswa, examMode string) {
	if s.NIS == "" && s.NISN == "" {
		return
	}

	var cred *schedDomain.ParticipantCredential
	var err error

	if s.NISN != "" {
		cred, _ = uc.credDB.FindByUsername(ctx, s.NISN)
	}
	if cred == nil && s.NIS != "" {
		cred, err = uc.credDB.FindByUsername(ctx, s.NIS)
	}

	if err != nil || cred == nil {
		return
	}

	var enc, iv []byte
	switch strings.ToUpper(examMode) {
	case "UTS":
		enc, iv = cred.PasswordUTSEnc, cred.PasswordUTSIV
	case "UH":
		enc, iv = cred.PasswordUHEnc, cred.PasswordUHIV
	case "SIM":
		enc, iv = cred.PasswordSIMEnc, cred.PasswordSIMIV
	default:
		enc, iv = cred.PasswordEnc, cred.PasswordIV
	}

	if len(enc) == 0 {
		if len(cred.PasswordEnc) > 0 {
			enc, iv = cred.PasswordEnc, cred.PasswordIV
		} else if len(cred.PasswordUTSEnc) > 0 {
			enc, iv = cred.PasswordUTSEnc, cred.PasswordUTSIV
		} else if len(cred.PasswordUHEnc) > 0 {
			enc, iv = cred.PasswordUHEnc, cred.PasswordUHIV
		} else if len(cred.PasswordSIMEnc) > 0 {
			enc, iv = cred.PasswordSIMEnc, cred.PasswordSIMIV
		}
	}

	if len(enc) > 0 {
		plain, err := uc.cipher.Decrypt(enc, iv)
		if err == nil {
			s.ExamPassword = plain
		}
	}
	s.Source = "SISWA"
}

func (uc *SiswaUseCase) generateCredential(ctx context.Context, nis string) (string, error) {
	examTypes, err := uc.examTypeUseCase.List(ctx)
	if err != nil {
		return "", err
	}
	return uc.generateCredentialWithExamTypes(ctx, nis, examTypes)
}

func (uc *SiswaUseCase) generateCredentialWithExamTypes(
	ctx context.Context,
	nis string,
	examTypes []cbtDomain.ExamType,
) (string, error) {
	plain, err := crypto.GenerateRandomPassword(6)
	if err != nil {
		return "", err
	}

	enc, iv, err := uc.cipher.Encrypt(plain)
	if err != nil {
		return "", err
	}

	cred := schedDomain.ParticipantCredential{
		NIS:         nis,
		Username:    nis,
		IsActive:    true,
		GeneratedBy: "system",
	}

	hasActiveExamType := false
	for _, et := range examTypes {
		if !et.IsActive {
			continue
		}
		hasActiveExamType = true
		switch et.ID {
		case cbtDomain.ExamTypeIDUTS:
			cred.PasswordUTSEnc = enc
			cred.PasswordUTSIV = iv
		case cbtDomain.ExamTypeIDUH:
			cred.PasswordUHEnc = enc
			cred.PasswordUHIV = iv
		case cbtDomain.ExamTypeIDSIM:
			cred.PasswordSIMEnc = enc
			cred.PasswordSIMIV = iv
		default:
			cred.PasswordEnc = enc
			cred.PasswordIV = iv
		}
	}

	if !hasActiveExamType {
		return "", ErrNoActiveExamType
	}

	if err := uc.credDB.Upsert(ctx, &cred); err != nil {
		return "", err
	}
	return plain, nil
}

var _ = time.Now // future use
