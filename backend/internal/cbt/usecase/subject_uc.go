package usecase

import (
	"cbt-engine-service/internal/cbt/domain"
	"cbt-engine-service/internal/cbt/repository/sqlite"
	"context"
	"log"
	"strings"

	"github.com/google/uuid"
)

type SubjectUseCase struct{ repo *sqlite.SubjectDB }

func NewSubjectUseCase(r *sqlite.SubjectDB) *SubjectUseCase { return &SubjectUseCase{repo: r} }

func (uc *SubjectUseCase) List(ctx context.Context, periodID string) ([]domain.Subject, error) {
	return uc.repo.List(ctx, periodID)
}

func (uc *SubjectUseCase) Create(ctx context.Context, periodID string, req domain.Subject) (*domain.Subject, error) {
	req.Kode = strings.TrimSpace(req.Kode)
	req.Nama = strings.TrimSpace(req.Nama)
	req.NamaSingkat = strings.TrimSpace(req.NamaSingkat)
	req.Kelompok = strings.TrimSpace(req.Kelompok)
	req.Tingkat = strings.TrimSpace(req.Tingkat)

	if periodID == "" {
		return nil, domain.ErrSubjectInvalid
	}
	if req.Kode == "" || req.Nama == "" || req.NamaSingkat == "" || req.Kelompok == "" || req.Tingkat == "" {
		return nil, domain.ErrSubjectInvalid
	}
	if req.Kelompok == "KEJURUAN" && strings.TrimSpace(req.JurusanID) == "" {
		return nil, domain.ErrSubjectInvalid
	}
	if req.Kelompok != "KEJURUAN" {
		req.JurusanID = ""
	}

	if exists, _ := uc.repo.ExistsKode(ctx, periodID, req.Kode, ""); exists {
		return nil, domain.ErrSubjectKodeTaken
	}

	req.ID = uuid.NewString()
	req.AcademicPeriodID = periodID

	if err := uc.repo.Create(ctx, &req); err != nil {
		return nil, err
	}
	return &req, nil
}

func (uc *SubjectUseCase) Update(ctx context.Context, periodID string, id string, req domain.Subject) (*domain.Subject, error) {
	existing, err := uc.repo.GetByID(ctx, id)
	if err != nil || existing == nil {
		return nil, domain.ErrSubjectNotFound
	}

	// pakai periode existing kalau periode context kosong
	if periodID == "" {
		periodID = existing.AcademicPeriodID
	}

	if req.Kode != "" && req.Kode != existing.Kode {
		if exists, _ := uc.repo.ExistsKode(ctx, periodID, req.Kode, id); exists {
			return nil, domain.ErrSubjectKodeTaken
		}
		existing.Kode = strings.TrimSpace(req.Kode)
	}
	if req.Nama != "" {
		existing.Nama = strings.TrimSpace(req.Nama)
	}
	if req.NamaSingkat != "" {
		existing.NamaSingkat = strings.TrimSpace(req.NamaSingkat)
	}
	if req.Kelompok != "" {
		existing.Kelompok = strings.TrimSpace(req.Kelompok)
	}
	if req.Tingkat != "" {
		existing.Tingkat = strings.TrimSpace(req.Tingkat)
	}
	if req.JurusanID != "" {
		existing.JurusanID = strings.TrimSpace(req.JurusanID)
	}

	if existing.Kelompok != "KEJURUAN" {
		existing.JurusanID = ""
	}
	if existing.Kelompok == "KEJURUAN" && existing.JurusanID == "" {
		return nil, domain.ErrSubjectInvalid
	}

	if err := uc.repo.Update(ctx, existing); err != nil {
		return nil, err
	}
	return existing, nil
}

func (uc *SubjectUseCase) Delete(ctx context.Context, id string) error {
	existing, err := uc.repo.GetByID(ctx, id)
	if err != nil || existing == nil {
		return domain.ErrSubjectNotFound
	}

	// Q4=B: cek referensi lessons & exam_schedules (semua periode).
	// Fallback: kalau query error (mis. tabel referensi rusak), log & lanjut.
	if count, err := uc.repo.CountUsages(ctx, id, ""); err != nil {
		log.Printf("[SubjectUC] CountUsages fallback (continue): %v", err)
	} else if count > 0 {
		return domain.ErrSubjectInUse
	}

	return uc.repo.Delete(ctx, id)
}
