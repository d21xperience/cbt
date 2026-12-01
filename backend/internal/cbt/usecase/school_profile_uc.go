package usecase

import (
	"context"
	"strings"

	"cbt-engine-service/internal/cbt/domain"
	cbtRepo "cbt-engine-service/internal/cbt/repository/sqlite"
)

const logoMaxLength = 2 * 1024 * 1024

type SchoolProfileUseCase struct {
	db *cbtRepo.SchoolProfileDB
}

func NewSchoolProfileUseCase(db *cbtRepo.SchoolProfileDB) *SchoolProfileUseCase {
	return &SchoolProfileUseCase{db: db}
}

func (uc *SchoolProfileUseCase) Get(ctx context.Context) (*domain.SchoolProfile, error) {
	return uc.db.Get(ctx)
}

// ListJurusan — expose daftar jurusan tenant (untuk dropdown di modul lain).
func (uc *SchoolProfileUseCase) ListJurusan(ctx context.Context) ([]domain.JurusanDetail, error) {
	return uc.db.ListJurusan(ctx)
}

func (uc *SchoolProfileUseCase) Update(ctx context.Context, p *domain.SchoolProfile) error {
	if p.LogoURL != "" {
		if !strings.HasPrefix(p.LogoURL, "data:image/") { return domain.ErrSchoolProfileLogoInvalid }
		if len(p.LogoURL) > logoMaxLength { return domain.ErrSchoolProfileLogoTooLarge }
	}

	if err := uc.db.Upsert(ctx, p); err != nil { return err }
	
	// ✅ Simpan data lengkap jurusan
	if len(p.JurusanLengkap) > 0 {
		return uc.db.UpsertJurusanLengkap(ctx, p.JurusanLengkap)
	}
	return nil
}
