// internal/cbt/delivery/http/handler.go
package http

import (
	archiveUsecase "cbt-engine-service/internal/archive/usecase"
	"cbt-engine-service/internal/cbt/domain"
	"cbt-engine-service/internal/cbt/repository"
	cbtUC "cbt-engine-service/internal/cbt/usecase"
	"cbt-engine-service/internal/middleware"
	platformRepo "cbt-engine-service/internal/platform/repository"
	platformUsecase "cbt-engine-service/internal/platform/usecase"
	proctoringUsecase "cbt-engine-service/internal/proctoring/usecase"
	schedulingDomain "cbt-engine-service/internal/scheduling/domain"
	schedRepo "cbt-engine-service/internal/scheduling/repository"
	schedulingUsecase "cbt-engine-service/internal/scheduling/usecase"
	"cbt-engine-service/internal/tenant"
	tenantPkg "cbt-engine-service/internal/tenant"
	"cbt-engine-service/pkg/auth"
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	"golang.org/x/crypto/bcrypt"
)

type CBTHandler struct {
	factory           *tenant.Factory
	tenantUC          *platformUsecase.TenantUseCase
	platformUserDB    *platformRepo.PlatformUserDB
	platformAdminDB   *schedRepo.AdminDB // FASE 3: admin di platform DB
	schedulingUC      *schedulingUsecase.SchedulingUseCase
	adminLoginUC      *schedulingUsecase.AdminLoginUseCase
	participantAuthUC *schedulingUsecase.ParticipantAuthUseCase
	credentialsUC     *schedulingUsecase.CredentialsUseCase
	examUC            *cbtUC.ExamUseCase
	archiveUC         *archiveUsecase.ArchiveUseCase
	proctoringUC      *proctoringUsecase.ProctoringUseCase
	sessionUC         repository.SessionRepository
	tokenUC           *cbtUC.TokenUseCase
	proctorUC         *schedulingUsecase.ProctorUseCase
	paymentUC         *cbtUC.PaymentUseCase
	keahlianDB        *platformRepo.KeahlianDB
}
type ExternalImportRequest struct {
	ExamID   string                                 `json:"exam_id"`
	Students []schedulingDomain.EligibleParticipant `json:"students"` // Atau parse dari CSV
}

type AdminLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	// TenantID string `json:"tenant_id,omitempty"`
}

func NewCBTHandler(
	sched *schedulingUsecase.SchedulingUseCase,
	adminLogin *schedulingUsecase.AdminLoginUseCase,
	participantAuth *schedulingUsecase.ParticipantAuthUseCase, // ← NEW
	credentials *schedulingUsecase.CredentialsUseCase, // ← NEW
	exam *cbtUC.ExamUseCase,
	arch *archiveUsecase.ArchiveUseCase,
	proc *proctoringUsecase.ProctoringUseCase,
	sessRepo repository.SessionRepository,
	tokenUC *cbtUC.TokenUseCase,
	proctorUC *schedulingUsecase.ProctorUseCase,
	paymentUC *cbtUC.PaymentUseCase,
	keahlianDB *platformRepo.KeahlianDB,
) *CBTHandler {
	return &CBTHandler{
		schedulingUC:      sched,
		adminLoginUC:      adminLogin,
		participantAuthUC: participantAuth,
		credentialsUC:     credentials,
		examUC:            exam,
		archiveUC:         arch,
		proctoringUC:      proc,
		sessionUC:         sessRepo,
		tokenUC:           tokenUC,
		proctorUC:         proctorUC,
		paymentUC:         paymentUC,
		keahlianDB:        keahlianDB,
	}
}

// SetFactory — Phase 3A: attach factory untuk tenant-scoped handlers.
// Dipanggil setelah NewCBTHandler dari main.go.
func (h *CBTHandler) SetFactory(
	factory *tenant.Factory,
	tenantUC *platformUsecase.TenantUseCase,
	platformUserDB *platformRepo.PlatformUserDB,
	keahlianDB *platformRepo.KeahlianDB,
	platformAdminDB ...*schedRepo.AdminDB,
) {
	h.factory = factory
	h.tenantUC = tenantUC
	h.platformUserDB = platformUserDB
	h.keahlianDB = keahlianDB
	if len(platformAdminDB) > 0 {
		h.platformAdminDB = platformAdminDB[0]
	}
}

type CreateSessionRequest struct {
	ExamID      string `json:"exam_id"`
	SemesterID  string `json:"semester_id"`
	SessionType string `json:"session_type"` // REGULER | SUSULAN
	StartTime   string `json:"start_time"`   // RFC3339
	EndTime     string `json:"end_time"`     // RFC3339
}

// ==========================================
// ADMIN HANDLERS
// ==========================================

type SyncRequest struct {
	PembelajaranID string `json:"pembelajaran_id"`
	SemesterID     string `json:"semester_id"`
}

func (h *CBTHandler) HandleSync(c *fiber.Ctx) error {
	var req SyncRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	count, err := h.schedulingUC.SyncParticipantsFromSiakad(c.Context(), req.PembelajaranID, req.SemesterID)
	if err != nil {
		log.Printf("[HANDLER] Sync failed: %v", err)
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"error": "Gagal sinkronisasi. Pastikan SIAKAD & Cloudflare Tunnel aktif."})
	}

	return c.JSON(fiber.Map{
		"message":      "Sinkronisasi berhasil",
		"synced_count": count,
	})
}

type SessionRequest struct {
	ExamID      string `json:"exam_id"`
	SessionType string `json:"session_type"` // REGULER / SUSULAN
	StartTime   string `json:"start_time"`
	EndTime     string `json:"end_time"`
}

// HandleCreateSession — persistence ke SQLite (bukan mock lagi)
func (h *CBTHandler) HandleCreateSession(c *fiber.Ctx) error {
	var req CreateSessionRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid body"})
	}
	if req.ExamID == "" || req.SessionType == "" || req.StartTime == "" || req.EndTime == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "exam_id, session_type, start_time, end_time wajib diisi",
		})
	}

	start, err := time.Parse(time.RFC3339, req.StartTime)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "start_time format harus RFC3339"})
	}
	end, err := time.Parse(time.RFC3339, req.EndTime)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "end_time format harus RFC3339"})
	}
	if !end.After(start) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "end_time harus setelah start_time"})
	}

	sess := &domain.ExamSession{
		ID:          uuid.NewString(),
		ExamID:      req.ExamID,
		SemesterID:  req.SemesterID,
		SessionType: domain.SessionType(req.SessionType),
		StartTime:   start,
		EndTime:     end,
		Status:      "SCHEDULED",
	}

	if h.sessionUC == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "Session repo belum siap"})
	}
	if err := h.sessionUC.CreateSession(c.Context(), sess); err != nil {
		log.Printf("[HANDLER] CreateSession: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Sesi ujian berhasil dibuat",
		"session": sess,
	})
}

type ArchiveRequest struct {
	SchoolID            string `json:"school_id"`
	SemesterID          string `json:"semester_id"`
	IsEndOfAcademicYear bool   `json:"is_end_of_academic_year"`
}

func (h *CBTHandler) HandleArchive(c *fiber.Ctx) error {
	var req ArchiveRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	// Ambil tenantID dari JWT context (server-side, BUKAN dari request)
	tenantID, _ := c.Locals("tenantID").(string)
	if tenantID == "" {
		// Fallback untuk legacy: pakai 'default'
		tenantID = c.Get("X-Tenant-Slug", "default")
	}

	if err := h.archiveUC.ArchiveAndReset(
		c.Context(),
		tenantID, // ← NEW
		req.SchoolID,
		req.SemesterID,
		req.IsEndOfAcademicYear,
	); err != nil {
		log.Printf("[HANDLER] Archive failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{
		"message":   "Archive & reset berhasil",
		"tenant_id": tenantID,
	})
}

// ==========================================
// PARTICIPANT HANDLERS
// ==========================================

// type LoginRequest struct {
// 	NISN           string `json:"nisn"`
// 	PembelajaranID string `json:"pembelajaran_id"` // Acts as ExamID for CBT
// }

// ============================================
// PHASE D1: Peserta Login (username + password)
// ============================================

type ParticipantLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *CBTHandler) HandleLogin(c *fiber.Ctx) error {
	var req ParticipantLoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if err := middleware.ValidateRequired(c, map[string]string{
		"username": req.Username,
		"password": req.Password,
	}); err != nil {
		return err
	}
	if err := middleware.MaxLen(c, "username", req.Username, 64); err != nil {
		return err
	}
	if err := middleware.MaxLen(c, "password", req.Password, 128); err != nil {
		return err
	}

	// Resolve tenant
	info := tenant.FromContext(c.UserContext())
	if info == nil || info.TenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   "tenant_not_resolved",
			"message": "Akses melalui subdomain tenant atau X-Tenant-Slug",
		})
	}

	if h.factory == nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "factory_unavailable"})
	}
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		log.Printf("[Handler] factory.Usecases: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}

	// BCR-1: login via siswa (single source of truth)
	examModeVal, _ := c.Locals("exam_mode").(string)
	siswa, err := uc.SiswaUC.LoginByNIS(c.Context(), req.Username, req.Password, examModeVal)
	if err != nil || siswa == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "NIS atau password salah"})
	}

	// JWT-A: uid = siswa.id (identity, deterministic)
	token, err := auth.GenerateTokenFull(siswa.ID, "PARTICIPANT", "", info.TenantID, 6*time.Hour)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal generate token"})
	}

	tenantSlug := info.Subdomain
	if tenantSlug == "" {
		tenantSlug = "default"
	}

	// D.2: Ambil Exam Mode untuk response
	examMode := ""
	if mode, mErr := uc.ParticipantUC.GetExamMode(c.Context()); mErr == nil {
		examMode = mode
	}
	return c.JSON(fiber.Map{
		"role":  "PARTICIPANT",
		"token": token,
		"user": fiber.Map{
			"id":     siswa.ID,
			"name":   siswa.Nama,
			"nis":    siswa.NIS,
			"nisn":   siswa.NISN,
			"class":  siswa.KelasNama,
			"tenant": tenantSlug,
		},
		"exam_mode":      examMode,
		"eligible_exams": []string{},
	})
}

// ============================================
// PHASE 3/5: SECURE HANDLERS — identity dari JWT
// ============================================

// HandleStartExam — participant_id & exam_id dari JWT (bukan body)
func (h *CBTHandler) HandleStartExam(c *fiber.Ctx) error {
	participantID, _ := c.Locals("userID").(string)
	examID, _ := c.Locals("examID").(string)
	if participantID == "" || examID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Identity tidak valid di token",
		})
	}

	// Session bootstrap (RC-2)
	if h.sessionUC != nil {
		if err := h.examUC.EnsureParticipantSession(c.Context(), participantID, examID, h.sessionUC); err != nil {
			log.Printf("[HANDLER] StartExam EnsureSession: %v", err)
		}
	}

	// Session bootstrap (RC-2)
	if h.sessionUC != nil {
		if err := h.examUC.EnsureParticipantSession(c.Context(), participantID, examID, h.sessionUC); err != nil {
			log.Printf("[HANDLER] StartExam EnsureSession: %v", err)
		}
	}

	// Timer guard — server authority
	if _, err := h.examUC.CheckTimer(c.Context(), participantID, examID, h.sessionUC); err != nil {
		if err == cbtUC.ErrExamExpired {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Waktu ujian sudah habis"})
		}
		if err == cbtUC.ErrExamNotStarted {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Ujian belum dimulai"})
		}
		// ErrExamNoSession → tetap izinkan, mungkin session belum di-assign
	}

	questions, err := h.examUC.StartExam(c.Context(), participantID, examID)
	if err != nil {
		log.Printf("[HANDLER] StartExam: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	// Tandai peserta IN_PROGRESS (untuk monitoring guru)
	if h.sessionUC != nil {
		if sess, _ := h.sessionUC.GetParticipantSession(c.Context(), participantID, examID); sess != nil {
			_ = h.sessionUC.MarkParticipantStarted(c.Context(), participantID, sess.ID)
		}
	}

	return c.JSON(fiber.Map{
		"status":    "exam_started",
		"questions": questions,
	})
}

// HandleSubmitAnswer — participant_id & exam_id dari JWT
// Body hanya butuh: { "question_id": "...", "answer": "..." }
type SubmitAnswerBody struct {
	QuestionID string `json:"question_id"`
	Answer     string `json:"answer"`
}

func (h *CBTHandler) HandleSubmitAnswer(c *fiber.Ctx) error {
	participantID, _ := c.Locals("userID").(string)
	examID, _ := c.Locals("examID").(string)
	if participantID == "" || examID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Identity tidak valid"})
	}

	var body SubmitAnswerBody
	if err := c.BodyParser(&body); err != nil || body.QuestionID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "question_id wajib"})
	}

	// Timer guard
	if _, err := h.examUC.CheckTimer(c.Context(), participantID, examID, h.sessionUC); err != nil {
		if err == cbtUC.ErrExamExpired {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "Waktu ujian habis. Jawaban tidak diterima.",
			})
		}
	}

	err := h.examUC.SubmitAnswer(c.Context(), participantID, examID, body.QuestionID, body.Answer)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal simpan jawaban"})
	}
	return c.JSON(fiber.Map{"status": "answer_saved"})
}

// HandleFinishExam — participant_id & exam_id dari JWT, no body
func (h *CBTHandler) HandleFinishExam(c *fiber.Ctx) error {
	participantID, _ := c.Locals("userID").(string)
	examID, _ := c.Locals("examID").(string)
	if participantID == "" || examID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Identity tidak valid"})
	}

	// Session bootstrap (RC-2)
	if h.sessionUC != nil {
		if err := h.examUC.EnsureParticipantSession(c.Context(), participantID, examID, h.sessionUC); err != nil {
			log.Printf("[HANDLER] FinishExam EnsureSession: %v", err)
		}
	}

	// Session bootstrap (RC-2)
	if h.sessionUC != nil {
		if err := h.examUC.EnsureParticipantSession(c.Context(), participantID, examID, h.sessionUC); err != nil {
			log.Printf("[HANDLER] FinishExam EnsureSession: %v", err)
		}
	}

	result, err := h.examUC.FinishExam(c.Context(), participantID, examID)
	if err != nil {
		log.Printf("[HANDLER] FinishExam: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal menyelesaikan ujian"})
	}

	// Tandai peserta COMPLETED
	if h.sessionUC != nil {
		if sess, _ := h.sessionUC.GetParticipantSession(c.Context(), participantID, examID); sess != nil {
			_ = h.sessionUC.MarkParticipantSubmitted(c.Context(), participantID, sess.ID)
		}
	}

	return c.JSON(fiber.Map{
		"status":          "exam_completed",
		"participant_id":  result.ParticipantID,
		"total_questions": result.TotalQuestions,
		"correct_answers": result.CorrectAnswers,
		"final_score":     result.FinalScore,
	})
}

// Tambahkan route di RegisterRoutes:
// admin.Post("/participants/import-external", h.HandleImportExternalCSV)

func (h *CBTHandler) HandleImportExternalCSV(c *fiber.Ctx) error {
	examID := c.FormValue("exam_id")
	semesterID := c.FormValue("semester_id")
	schoolName := c.FormValue("school_name")

	if examID == "" || semesterID == "" || schoolName == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "exam_id, semester_id, dan school_name wajib diisi"})
	}

	// 1. Ambil file dari form-data
	fileHeader, err := c.FormFile("csv_file")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "File CSV (csv_file) tidak ditemukan"})
	}

	// 2. Batasi ukuran file maksimal 10MB (Mencegah spam upload yang memenuhi disk temp VPS)
	if fileHeader.Size > 10*1024*1024 {
		return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{"error": "Ukuran file CSV maksimal 10MB"})
	}

	// 3. Buka file (Fiber otomatis menyimpan file > 2MB di temporary disk, bukan di RAM)
	file, err := fileHeader.Open()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal membuka file"})
	}
	defer file.Close()

	// 4. Proses streaming ke UseCase
	count, err := h.schedulingUC.ImportExternalFromCSV(c.Context(), examID, semesterID, schoolName, file)
	if err != nil {
		log.Printf("[HANDLER] Import CSV failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{
		"message":        "Import peserta eksternal berhasil",
		"imported_count": count,
	})
}

// HandleAdminLogin — login admin tenant.
// FASE 3b: prioritas tenant DB (dev), fallback ke platform DB (tenant baru).
func (h *CBTHandler) HandleAdminLogin(c *fiber.Ctx) error {
	var req AdminLoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if req.Username == "" || req.Password == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "username & password wajib diisi"})
	}

	// Phase 3A: prefer factory
	if h.factory != nil {
		info := tenant.FromContext(c.UserContext())
		if info == nil || info.TenantID == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":   "tenant_not_resolved",
				"message": "Akses melalui subdomain tenant atau X-Tenant-Slug (dev)",
			})
		}

		uc, err := h.factory.Usecases(c.UserContext())
		if err != nil {
			log.Printf("[Handler] factory.Usecases failed: %v", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "tenant_db_unavailable",
			})
		}

		tenantKey := info.Subdomain
		if tenantKey == "" {
			tenantKey = "default"
		}

		// ── FASE 3b STEP 1: coba login di tenant DB dulu (kompatibilitas dev)
		res, err := uc.AdminLoginUC.Login(c.Context(), tenantKey, req.Username, req.Password)

		// ── FASE 3b STEP 2: fallback ke platform DB jika gagal
		if (err != nil || res == nil) && h.platformAdminDB != nil {
			log.Printf("[Handler] Login tenant DB gagal, fallback ke platform DB (tenant=%s, err=%v)", tenantKey, err)

			platformAdmin, pErr := h.platformAdminDB.FindByUsername(c.Context(), info.TenantID, req.Username)
			if pErr != nil {
				log.Printf("[Handler] platformAdminDB.FindByUsername error: %v", pErr)
			} else if platformAdmin == nil {
				log.Printf("[Handler] Admin '%s' tidak ditemukan di platform DB (tenant=%s)", req.Username, tenantKey)
			} else if !platformAdmin.IsActive {
				log.Printf("[Handler] Admin '%s' di platform DB tidak aktif", req.Username)
			} else if bcrypt.CompareHashAndPassword([]byte(platformAdmin.PasswordHash), []byte(req.Password)) != nil {
				log.Printf("[Handler] Password admin '%s' di platform DB salah", req.Username)
			} else {
				// Login sukses via platform DB
				res = &schedulingUsecase.AdminLoginResult{
					AdminID:  platformAdmin.ID,
					Username: platformAdmin.Username,
					Role:     platformAdmin.Role,
					TenantID: platformAdmin.TenantID,
				}
				err = nil
			}
		}

		if err != nil || res == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Username atau password salah"})
		}

		if res.Role != "ADMIN" && res.Role != "SUPER_ADMIN" {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "Role tidak diizinkan di endpoint ini",
				"role":  res.Role,
			})
		}

		token, err := auth.GenerateTokenFull(res.AdminID, res.Role, "", info.TenantID, schedulingUsecase.AdminTokenDuration)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal generate token"})
		}

		// D.3 Enhancement: Ambil exam_mode saat login
		examMode := ""
		if mode, _ := uc.ParticipantUC.GetExamMode(c.Context()); mode != "" {
			examMode = mode
		}

		return c.JSON(fiber.Map{
			"token":     token,
			"role":      res.Role,
			"exam_mode": examMode,
			"user": fiber.Map{
				"id":        res.AdminID,
				"username":  res.Username,
				"role":      res.Role,
				"tenant_id": info.TenantID,
			},
		})
	}

	// === Legacy fallback (tanpa factory) ===
	tenantID := c.Get("X-Tenant-Slug", "default")
	res, err := h.adminLoginUC.Login(c.Context(), tenantID, req.Username, req.Password)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Username atau password salah"})
	}
	if res.Role != "ADMIN" && res.Role != "SUPER_ADMIN" {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Role tidak diizinkan di endpoint ini",
			"role":  res.Role,
		})
	}
	token, err := auth.GenerateTokenFull(res.AdminID, res.Role, "", res.TenantID, schedulingUsecase.AdminTokenDuration)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal generate token"})
	}
	return c.JSON(fiber.Map{
		"token":     token,
		"role":      res.Role,
		"exam_mode": "",
		"user": fiber.Map{
			"id":        res.AdminID,
			"username":  res.Username,
			"role":      res.Role,
			"tenant_id": res.TenantID,
		},
	})
}

// HandleSuperAdminLogin — endpoint terpisah untuk halaman /super
// HandleSuperAdminLogin — platform-scoped login.
// Super admin dari PLATFORM DB, bukan tenant DB.
func (h *CBTHandler) HandleSuperAdminLogin(c *fiber.Ctx) error {
	var req AdminLoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if req.Username == "" || req.Password == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "username & password wajib diisi"})
	}

	// Phase 3A: prefer platform DB
	if h.platformUserDB != nil {
		user, err := h.platformUserDB.FindByUsername(c.Context(), req.Username)
		if err != nil {
			log.Printf("[Handler] PlatformUser.FindByUsername error: %v", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal_error"})
		}
		if user == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Username atau password salah"})
		}
		if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Username atau password salah"})
		}

		// Platform user: no tenant_id
		token, err := auth.GenerateTokenFull(user.ID, user.Role, "", "", 8*time.Hour)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal generate token"})
		}
		return c.JSON(fiber.Map{
			"token": token,
			"role":  user.Role,
			"user": fiber.Map{
				"id":       user.ID,
				"username": user.Username,
				"role":     user.Role,
			},
		})
	}

	// === Legacy fallback ===
	res, err := h.adminLoginUC.LoginSuperAdmin(c.Context(), req.Username, req.Password)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Username atau password salah"})
	}
	token, err := auth.GenerateTokenFull(res.AdminID, res.Role, "", res.TenantID, schedulingUsecase.SuperTokenDuration)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal generate token"})
	}
	return c.JSON(fiber.Map{
		"token": token,
		"role":  res.Role,
		"user": fiber.Map{
			"id":        res.AdminID,
			"username":  res.Username,
			"role":      res.Role,
			"tenant_id": res.TenantID,
		},
	})
}

func (h *CBTHandler) HandleDownloadTemplate(c *fiber.Ctx) error {
	xls := excelize.NewFile()

	// ==========================================
	// SHEET 1: BANK SOAL
	// ==========================================
	sheet1 := "Bank_Soal"
	xls.SetSheetName("Sheet1", sheet1)

	// Header dengan styling
	headers := []string{
		"question_type", "question_text", "media_url",
		"opt_a", "opt_b", "opt_c", "opt_d", "opt_e",
		"correct_option", "score", "rubric",
	}

	// Style header (biru, bold, putih)
	headerStyle, _ := xls.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#FFFFFF", Size: 12},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#2563EB"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border:    []excelize.Border{{Type: "left", Color: "#000000", Style: 1}, {Type: "top", Color: "#000000", Style: 1}, {Type: "right", Color: "#000000", Style: 1}, {Type: "bottom", Color: "#000000", Style: 1}},
	})

	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		xls.SetCellValue(sheet1, cell, h)
		xls.SetCellStyle(sheet1, cell, cell, headerStyle)
	}

	// Lebar kolom otomatis
	xls.SetColWidth(sheet1, "A", "A", 15) // question_type
	xls.SetColWidth(sheet1, "B", "B", 50) // question_text
	xls.SetColWidth(sheet1, "C", "C", 40) // media_url
	xls.SetColWidth(sheet1, "D", "H", 30) // opsi A-E
	xls.SetColWidth(sheet1, "I", "I", 15) // correct
	xls.SetColWidth(sheet1, "J", "J", 10) // score
	xls.SetColWidth(sheet1, "K", "K", 40) // rubric

	// ==========================================
	// CONTOH SOAL (5 baris contoh dengan berbagai tipe)
	// ==========================================
	examples := [][]interface{}{
		// 1. PG Biasa
		{"PG", "Berapakah hasil dari 15 + 25?", "", "30", "35", "40", "45", "", "C", "10", ""},

		// 2. PG dengan Rumus Matematika (LaTeX)
		{"PG", "Nilai dari $\\lim_{x \\to 0} \\frac{\\sin x}{x}$ adalah...", "", "0", "1", "$\\infty$", "Tidak ada", "", "B", "10", ""},

		// 3. PG dengan Gambar (URL CDN)
		{"PG", "Perhatikan gambar berikut. <img src='https://cdn.sekolah.id/img/dna.png' />. Gambar tersebut menunjukkan struktur...", "", "RNA", "DNA", "Protein", "Lemak", "", "B", "10", ""},

		// 4. PG dengan Huruf Arab (Bahasa Arab)
		{"PG", "مَا مَعْنَى كَلِمَة 'مَدْرَسَة' ؟", "", "بيت", "مدرسة", "كتاب", "قلم", "", "B", "10", ""},

		// 5. ESSAY dengan Rubrik
		{"ESSAY", "Jelaskan proses fotosintesis secara singkat!", "", "", "", "", "", "", "", "20", "Sebutkan klorofil (5), cahaya matahari (5), CO2+H2O (5), glukosa+O2 (5)"},

		// 6. AUDIO (Listening)
		{"AUDIO", "Dengarkan audio berikut dan jawab pertanyaan. <audio src='https://cdn.sekolah.id/audio/listening1.mp3' />. Apa topik pembicaraan?", "", "Cuaca", "Liburan", "Sekolah", "Kesehatan", "", "C", "15", ""},
	}

	for rowIdx, row := range examples {
		for colIdx, val := range row {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, rowIdx+2)
			xls.SetCellValue(sheet1, cell, val)
		}
	}

	// ==========================================
	// SHEET 2: PANDUAN
	// ==========================================
	sheet2 := "Panduan"
	xls.NewSheet(sheet2)

	guides := [][]interface{}{
		{"KOLOM", "PENJELASAN", "CONTOH"},
		{"question_type", "Tipe soal: PG, ESSAY, MATCHING, HOTSPOT, AUDIO", "PG"},
		{"question_text", "Teks soal. Boleh mengandung HTML, LaTeX ($...$), atau tag <img>/<audio>", "Nilai $x^2$ adalah..."},
		{"media_url", "URL gambar/audio utama (opsional). Upload dulu ke CDN/Object Storage", "https://cdn.sekolah.id/img/soal1.png"},
		{"opt_a s/d opt_e", "Pilihan jawaban. Kosongkan untuk ESSAY", "Jakarta"},
		{"correct_option", "Kunci jawaban (A/B/C/D/E). Kosongkan untuk ESSAY", "C"},
		{"score", "Bobot nilai soal", "10"},
		{"rubric", "Rubrik penilaian khusus ESSAY (opsional)", "Sebutkan 3 unsur = 10 poin"},
		{"", "", ""},
		{"FORMAT KHUSUS:", "", ""},
		{"LaTeX (Rumus)", "Gunakan $...$ untuk inline, $$...$$ untuk block", "$\\frac{a}{b}$ atau $$\\int_0^1 x dx$$"},
		{"Gambar Inline", "Gunakan tag HTML <img> di question_text", "<img src='https://...' />"},
		{"Audio Inline", "Gunakan tag HTML <audio> di question_text", "<audio src='https://...' controls />"},
		{"Huruf Arab/Sunda", "Langsung ketik, sistem mendukung UTF-8", "مدرسة atau ᮞᮥᮔ᮪ᮓ"},
	}

	for rowIdx, row := range guides {
		for colIdx, val := range row {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, rowIdx+1)
			xls.SetCellValue(sheet2, cell, val)
			if rowIdx == 0 {
				xls.SetCellStyle(sheet2, cell, cell, headerStyle)
			}
		}
	}
	xls.SetColWidth(sheet2, "A", "A", 25)
	xls.SetColWidth(sheet2, "B", "B", 60)
	xls.SetColWidth(sheet2, "C", "C", 50)

	// ==========================================
	// RESPONSE: Stream file ke browser
	// ==========================================
	c.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set("Content-Disposition", "attachment; filename=template_bank_soal_cbt.xlsx")

	return xls.Write(c.Response().BodyWriter())
}

// Tambahkan route di RegisterRoutes:
// admin.Post("/questions/import", h.HandleImportQuestions)

func (h *CBTHandler) HandleImportQuestions(c *fiber.Ctx) error {
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}

	// 1. Cek apakah request berupa JSON (mode Paste)
	if c.Get("Content-Type") == "application/json" || strings.Contains(c.Get("Content-Type"), "application/json") {
		var req struct {
			ExamID    string            `json:"exam_id"`
			Questions []domain.Question `json:"questions"`
		}

		if err := c.BodyParser(&req); err != nil {
			return c.Status(400).JSON(fiber.Map{"error": "invalid_json_body", "detail": err.Error()})
		}
		if req.ExamID == "" || len(req.Questions) == 0 {
			return c.Status(400).JSON(fiber.Map{"error": "validation_failed", "message": "exam_id dan questions wajib diisi"})
		}

		// Asumsi: ImportQuestionsFromPaste sudah ada di Usecase (dari audit sebelumnya)
		count, errImport := uc.ExamUC.ImportQuestionsFromPaste(c.Context(), req.ExamID, req.Questions)
		if errImport != nil {
			return c.Status(500).JSON(fiber.Map{"error": errImport.Error()})
		}

		return c.JSON(fiber.Map{
			"message":        "Import (Paste) berhasil",
			"imported_count": count,
		})
	}

	// 2. Fallback: Mode File Upload (CSV / Excel)
	examID := c.FormValue("exam_id")
	fileHeader, err := c.FormFile("file_soal")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "File tidak ditemukan atau Content-Type tidak dikenali"})
	}

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	file, _ := fileHeader.Open()
	defer file.Close()

	var count int
	var errImport error

	switch ext {
	case ".csv":
		count, errImport = uc.ExamUC.ImportQuestionsFromCSV(c.Context(), examID, file)
	case ".xlsx", ".xls":
		count, errImport = uc.ExamUC.ImportQuestionsFromExcel(c.Context(), examID, file)
	default:
		return c.Status(400).JSON(fiber.Map{"error": "Format file harus .csv atau .xlsx"})
	}

	if errImport != nil {
		return c.Status(500).JSON(fiber.Map{"error": errImport.Error()})
	}

	return c.JSON(fiber.Map{
		"message":        "Import (File) berhasil",
		"format":         ext,
		"imported_count": count,
	})
}

type PasteQuestionRequest struct {
	ExamID    string `json:"exam_id"`
	Questions []struct {
		Text          string  `json:"text"`
		MediaURL      string  `json:"media_url,omitempty"`
		OptA          string  `json:"opt_a"`
		OptB          string  `json:"opt_b"`
		OptC          string  `json:"opt_c"`
		OptD          string  `json:"opt_d"`
		OptE          string  `json:"opt_e,omitempty"`
		CorrectOption string  `json:"correct_option"`
		QuestionType  string  `json:"question_type,omitempty"` // PG, ESSAY, CODING, dll
		Score         float64 `json:"score,omitempty"`
		Rubric        string  `json:"rubric,omitempty"`
	} `json:"questions"`
}

func (h *CBTHandler) HandleImportPaste(c *fiber.Ctx) error {
	var req PasteQuestionRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Format JSON tidak valid"})
	}

	if req.ExamID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "exam_id wajib diisi"})
	}

	if len(req.Questions) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Array questions kosong"})
	}

	// Konversi dari request struct ke domain.Question
	batch := make([]domain.Question, 0, len(req.Questions))
	for _, q := range req.Questions {
		if q.Text == "" {
			continue // Skip soal kosong
		}

		// Bangun JSON options
		optionsMap := map[string]string{
			"A": q.OptA,
			"B": q.OptB,
			"C": q.OptC,
			"D": q.OptD,
		}
		if q.OptE != "" {
			optionsMap["E"] = q.OptE
		}
		optionsJSON, _ := json.Marshal(optionsMap)

		qType := domain.TypePG
		if q.QuestionType != "" {
			qType = domain.QuestionType(strings.ToUpper(q.QuestionType))
		}

		score := q.Score
		if score == 0 {
			score = 10 // Default score
		}

		batch = append(batch, domain.Question{
			ExamID:        req.ExamID,
			QuestionType:  qType,
			QuestionText:  q.Text,
			MediaURL:      q.MediaURL,
			Options:       optionsJSON,
			CorrectOption: strings.ToUpper(q.CorrectOption),
			Score:         score,
			Rubric:        q.Rubric,
		})
	}

	// 🔥 Panggil method UseCase (bukan akses repo langsung!)
	count, err := h.examUC.ImportQuestionsFromPaste(c.Context(), req.ExamID, batch)
	if err != nil {
		log.Printf("[HANDLER] Import paste failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{
		"message":        "Import paste berhasil",
		"exam_id":        req.ExamID,
		"imported_count": count,
	})
}

// HandleGetTimer — server-side authoritative timer
func (h *CBTHandler) HandleGetTimer(c *fiber.Ctx) error {
	// Ambil dari JWT (middleware sudah set ini)
	participantID, _ := c.Locals("userID").(string)
	examID, _ := c.Locals("examID").(string)
	if participantID == "" || examID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Identity tidak valid"})
	}

	resp, err := h.examUC.CheckTimer(c.Context(), participantID, examID, h.sessionUC)
	if err != nil {
		// Tetap kirim timer info, hanya saja status = NOT_STARTED / EXPIRED
		if err == cbtUC.ErrExamNotStarted || err == cbtUC.ErrExamExpired || err == cbtUC.ErrExamNoSession {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error":             err.Error(),
				"status":            resp.Status,
				"remaining_seconds": resp.RemainingSeconds,
				"server_time":       resp.ServerTime,
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(resp)
}

// HandleBatchAnswer — autosave batching
func (h *CBTHandler) HandleBatchAnswer(c *fiber.Ctx) error {
	participantID, _ := c.Locals("userID").(string)
	examID, _ := c.Locals("examID").(string)
	if participantID == "" || examID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Identity tidak valid"})
	}

	var req domain.AnswerBatchRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid body"})
	}
	if len(req.Answers) == 0 {
		return c.JSON(fiber.Map{"status": "noop", "accepted": 0})
	}

	// Session bootstrap (RC-2)
	if h.sessionUC != nil {
		if err := h.examUC.EnsureParticipantSession(c.Context(), participantID, examID, h.sessionUC); err != nil {
			log.Printf("[HANDLER] StartExam EnsureSession: %v", err)
		}
	}

	// Timer guard — server authority
	if _, err := h.examUC.CheckTimer(c.Context(), participantID, examID, h.sessionUC); err != nil {
		if err == cbtUC.ErrExamExpired {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "Waktu ujian habis. Jawaban tidak diterima.",
			})
		}
		if err == cbtUC.ErrExamNotStarted {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "Ujian belum dimulai.",
			})
		}
	}

	if err := h.examUC.BatchSubmitAnswers(c.Context(), participantID, examID, req.Answers); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{
		"status":   "accepted",
		"accepted": len(req.Answers),
	})
}

// ============================================
// PHASE 5: Participant Exam List & History
// ============================================

// HandleGetActiveExams — daftar ujian yang eligible untuk peserta
// Identity dari JWT (middleware sudah set userID)
func (h *CBTHandler) HandleGetActiveExams(c *fiber.Ctx) error {
	participantID, _ := c.Locals("userID").(string)
	if participantID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Identity tidak valid"})
	}

	// Pakai examDB melalui examUC (tambahkan method passthrough) atau langsung
	exams, err := h.examUC.GetParticipantExams(c.Context(), participantID)
	if err != nil {
		log.Printf("[HANDLER] GetActiveExams: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	// Enrich dengan derived status (NOT_STARTED / ACTIVE / EXPIRED)
	now := time.Now()
	for i := range exams {
		p := &exams[i]
		start, _ := time.Parse(time.RFC3339, p.StartTime)
		end, _ := time.Parse(time.RFC3339, p.EndTime)
		switch {
		case p.ParticipantStat == "COMPLETED":
			p.SessionStatus = "COMPLETED"
		case now.Before(start):
			p.SessionStatus = "NOT_STARTED"
		case now.After(end):
			p.SessionStatus = "EXPIRED"
		default:
			p.SessionStatus = "ACTIVE"
		}
	}

	return c.JSON(fiber.Map{
		"status": "ok",
		"data":   exams,
	})
}

// HandleGetExamHistory — riwayat ujian peserta
func (h *CBTHandler) HandleGetExamHistory(c *fiber.Ctx) error {
	participantID, _ := c.Locals("userID").(string)
	if participantID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Identity tidak valid"})
	}

	history, err := h.examUC.GetParticipantHistory(c.Context(), participantID)
	if err != nil {
		log.Printf("[HANDLER] GetExamHistory: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "data": history})
}

// HandleVerifyToken — verifikasi token ujian (opsional, proctor gated)
// MVP: return valid=true selama JWT valid & exam_id di token cocok.
// Token fisik (6 huruf dari proctor) belum diimplementasi; akan disambung di PHASE 10
// jika UI admin untuk generate token proctor sudah ada.
func (h *CBTHandler) HandleVerifyToken(c *fiber.Ctx) error {
	participantID, _ := c.Locals("userID").(string)
	if participantID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Identity tidak valid"})
	}

	examID := c.Params("examId")
	if examID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "examId wajib di path"})
	}

	var body struct {
		Token string `json:"token"`
	}
	if err := c.BodyParser(&body); err != nil || body.Token == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "token wajib di body"})
	}

	// 1. Cari session peserta untuk exam ini
	sess, err := h.sessionUC.GetParticipantSession(c.Context(), participantID, examID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	if sess == nil {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Anda tidak terdaftar di ujian ini",
		})
	}

	// 2. Cek window waktu & status
	now := time.Now()
	status := sess.DeriveStatus(now, false)
	if status == domain.ExamNotStarted {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error":  "Ujian belum dimulai",
			"status": "NOT_STARTED",
		})
	}
	if status == domain.ExamExpired {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error":  "Waktu ujian sudah habis",
			"status": "EXPIRED",
		})
	}
	if status == domain.ExamSubmitted {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error":  "Anda sudah menyelesaikan ujian ini",
			"status": "SUBMITTED",
		})
	}

	// 3. Cek sesi status (jangan sampai CLOSED)
	if sess.Status == "CLOSED" {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sesi ujian sudah ditutup"})
	}

	// 4. Verify token proctor
	valid, err := h.tokenUC.Verify(c.Context(), sess.ID, body.Token)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	if !valid {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"valid": false,
			"error": "Token tidak valid atau sudah expired",
		})
	}

	// 5. Terbitkan JWT-B dengan exam_id
	// 5. Terbitkan JWT-B dengan exam_id + tenant_id
	tenantUUID := ""
	if info := tenant.FromContext(c.UserContext()); info != nil {
		tenantUUID = info.TenantID
	}
	jwtB, err := auth.GenerateTokenFull(participantID, "PARTICIPANT", examID, tenantUUID, 6*time.Hour)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal generate JWT-B"})
	}

	return c.JSON(fiber.Map{
		"valid":      true,
		"token":      jwtB, // ← JWT-B
		"session_id": sess.ID,
		"exam_id":    examID,
		"message":    "Token terverifikasi",
	})
}

// HandleGetCurrentToken — proctor view token aktif
func (h *CBTHandler) HandleGetCurrentToken(c *fiber.Ctx) error {
	sessionID := c.Params("sessionId")
	if sessionID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "sessionId wajib"})
	}
	t, err := h.tokenUC.GetCurrent(c.Context(), sessionID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	if t == nil {
		return c.JSON(fiber.Map{"token": "", "message": "Belum ada token aktif"})
	}
	return c.JSON(fiber.Map{
		"token":             t.Token,
		"valid_from":        t.ValidFrom,
		"valid_until":       t.ValidUntil,
		"remaining_seconds": int64(time.Until(t.ValidUntil).Seconds()),
	})
}

// HandleRotateTokenManual — proctor rotate manual
func (h *CBTHandler) HandleRotateTokenManual(c *fiber.Ctx) error {
	sessionID := c.Params("sessionId")
	adminID, _ := c.Locals("userID").(string)
	t, err := h.tokenUC.Rotate(c.Context(), sessionID, adminID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(t)
}

// HandleGetTenantConfig — stub single-tenant.
// Multi-tenant SaaS akan diimplementasi di PHASE 10.
func (h *CBTHandler) HandleGetTenantConfig(c *fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "slug wajib",
		})
	}

	if h.tenantUC == nil {
		return c.JSON(fiber.Map{
			"slug":                   slug,
			"school_name":            "CBT Engine",
			"logo_url":               "",
			"is_suspended":           false,
			"is_active":              true,
			"jenjang":                "SMA",
			"program_duration_years": 3,
		})
	}

	tenant, err := h.tenantUC.GetTenantBySubdomain(c.Context(), slug)
	if err != nil {
		log.Printf("[Handler] GetTenantConfig failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "gagal memuat config tenant",
		})
	}
	if tenant == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "tenant_not_found",
		})
	}

	// Default fallback kalau kosong
	jenjang := tenant.Jenjang
	if jenjang == "" {
		jenjang = "SMA"
	}
	duration := tenant.ProgramDurationYears
	if duration <= 0 {
		duration = 3
	}

	// ── Sinkronisasi Logo: Baca dari Tenant DB (school_profile)
	logoURL := tenant.LogoURL
	if h.factory != nil {
		tctx := context.Background()
		tctx = tenantPkg.WithTenantInfo(tctx, &tenantPkg.TenantInfo{
			TenantID:  tenant.TenantID,
			Subdomain: tenant.Subdomain,
			DBPath:    tenant.DBPath,
		})
		if uc, err := h.factory.Usecases(tctx); err == nil && uc.SchoolProfileUC != nil {
			if ext, err := uc.SchoolProfileUC.Get(tctx); err == nil && ext.LogoURL != "" {
				logoURL = ext.LogoURL
			}
		}
	}

	return c.JSON(fiber.Map{
		"slug":                   tenant.Subdomain,
		"npsn":                   tenant.NPSN,
		"school_name":            tenant.SchoolName,
		"jenjang":                jenjang,  // ← NEW
		"program_duration_years": duration, // ← NEW
		"logo_url":               logoURL,
		"is_suspended":           tenant.IsSuspended,
		"is_active":              tenant.IsActive,
	})
}

// HandleListSchools — platform-scoped: list semua tenant dari platform DB.
func (h *CBTHandler) HandleListSchools(c *fiber.Ctx) error {
	if h.tenantUC == nil {
		// Fallback legacy
		return c.JSON(fiber.Map{
			"status": "ok",
			"data": []fiber.Map{
				{
					"slug":       "default",
					"name":       "CBT Engine",
					"logo_url":   "",
					"is_active":  true,
					"portal_url": "/auth/participant",
				},
			},
		})
	}

	tenants, err := h.tenantUC.ListAll(c.Context())
	if err != nil {
		log.Printf("[Handler] ListAll tenants failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "gagal memuat daftar sekolah",
		})
	}

	data := make([]fiber.Map, 0, len(tenants))
	for _, t := range tenants {
		// ── Fetch Logo Langsung dari File SQLite (Bypass Context)
		logoURL := t.LogoURL
		if h.tenantUC != nil && t.Subdomain != "" {
			if resolution, err := h.tenantUC.ResolveBySubdomain(c.Context(), t.Subdomain); err == nil && resolution != nil && resolution.DBPath != "" {
				db, errDB := sql.Open("sqlite3", resolution.DBPath)
				if errDB == nil {
					var logo string
					_ = db.QueryRow("SELECT logo_url FROM school_profile WHERE id='singleton'").Scan(&logo)
					if logo != "" {
						logoURL = logo
					}
					db.Close()
				}
			}
		}

		// ── FASE 2: Sertakan field operasional (package_tier, billing_type,
		//    max_participants, sync_locked) + alias `id` agar frontend
		//    `findIndex((s) => s.id === ...)` berfungsi.
		data = append(data, fiber.Map{
			"id":                     t.TenantID, // alias untuk frontend
			"tenant_id":              t.TenantID,
			"slug":                   t.Subdomain,
			"subdomain":              t.Subdomain,
			"name":                   t.SchoolName,
			"school_name":            t.SchoolName,
			"npsn":                   t.NPSN,
			"contact_email":          t.ContactEmail,
			"contact_phone":          t.ContactPhone,
			"jenjang":                t.Jenjang,
			"program_duration_years": t.ProgramDurationYears,
			"status":                 t.Status,
			"is_active":              t.IsActive && !t.IsSuspended,
			"is_suspended":           t.IsSuspended,
			"suspended_reason":       t.SuspendReason,
			"package_tier":           t.PackageTier,
			"billing_type":           t.BillingType,
			"max_participants":       t.MaxParticipants,
			"sync_locked":            t.SyncLocked,
			"logo_url":               logoURL,
			"portal_url":             "/auth/participant",
			"created_at":             t.CreatedAt,
			"updated_at":             t.UpdatedAt,
		})
	}

	return c.JSON(fiber.Map{"status": "ok", "data": data})
}

// PHASE D1: Admin credential management
// ============================================

type GenerateCredentialsRequest struct {
	ExamID    string `json:"exam_id"`
	ValidDays int    `json:"valid_days"` // 0 = permanen
	Overwrite bool   `json:"overwrite"`  // true = regenerate meski sudah ada
}

func (h *CBTHandler) HandleGenerateCredentials(c *fiber.Ctx) error {
	var req GenerateCredentialsRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid body"})
	}
	if req.ExamID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "exam_id wajib"})
	}

	adminID, _ := c.Locals("userID").(string)

	list, err := h.credentialsUC.GenerateForExam(c.Context(), req.ExamID, adminID, req.ValidDays)
	if err != nil {
		log.Printf("[HANDLER] GenerateCredentials: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{
		"status": "ok",
		"count":  len(list),
		"data":   list, // ⚠️ password plaintext — kirim sekali, tidak disimpan di response log
	})
}

func (h *CBTHandler) HandleViewCredentials(c *fiber.Ctx) error {
	examID := c.Query("exam_id")
	if examID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "exam_id wajib"})
	}

	list, err := h.credentialsUC.ViewByExamID(c.Context(), examID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "data": list})
}

// HandleHeartbeat — keepalive proctoring
func (h *CBTHandler) HandleHeartbeat(c *fiber.Ctx) error {
	participantID, _ := c.Locals("userID").(string)
	examID, _ := c.Locals("examID").(string)
	if participantID == "" || examID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Identity tidak valid"})
	}

	// Cek banned di Redis (via proctoring repo)
	if h.proctoringUC != nil {
		// ... opsional: cek banned
	}
	return c.JSON(fiber.Map{"status": "alive"})
}

// HandleTelemetry — proctoring events
func (h *CBTHandler) HandleTelemetry(c *fiber.Ctx) error {
	participantID, _ := c.Locals("userID").(string)
	examID, _ := c.Locals("examID").(string)
	if participantID == "" || examID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Identity tidak valid"})
	}

	var body struct {
		EventType string `json:"event_type"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid body"})
	}

	// Return action default (WARN). Force submit logic di D2+ / proctoring polish
	return c.JSON(fiber.Map{
		"status": "recorded",
		"action": "NONE",
		"event":  body.EventType,
	})
}

// HandleListSessions — proctor panel: list sesi + status token
func (h *CBTHandler) HandleListSessions(c *fiber.Ctx) error {
	examID := c.Query("exam_id")
	activeOnly := c.Query("active_only") == "true"

	if h.factory == nil {
		return c.Status(500).JSON(fiber.Map{"error": "factory_unavailable"})
	}
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}

	list, err := uc.SessionRepo.ListSessions(c.Context(), examID, activeOnly)
	if err != nil {
		log.Printf("[HANDLER] ListSessions: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"status": "ok", "data": list, "count": len(list)})
}

// ============================================
// D2.6: Proctor
// ============================================

type ProctorLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	TenantID string `json:"tenant_id,omitempty"`
}

func (h *CBTHandler) HandleProctorLogin(c *fiber.Ctx) error {
	var req ProctorLoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid body"})
	}
	if req.Username == "" || req.Password == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "username & password wajib"})
	}

	// ✅ Resolve tenant dari server context (BUKAN dari body)
	info := tenant.FromContext(c.UserContext())
	if info == nil || info.TenantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   "tenant_not_resolved",
			"message": "Akses melalui subdomain tenant atau X-Tenant-Slug",
		})
	}

	// ✅ Proctor login pakai SUBDOMAIN (DB query) bukan UUID
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil || uc.ProctorUC == nil {
		log.Printf("[Handler] factory.Usecases (proctor-login): %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "tenant_db_unavailable",
		})
	}
	res, err := uc.ProctorUC.Login(c.Context(), info.TenantID, req.Username, req.Password)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Username atau password salah"})
	}
	// ✅ JWT pakai UUID (untuk TenantGuard)
	token, err := auth.GenerateTokenFull(res.ProctorID, res.Role, "", info.TenantID, 12*time.Hour)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal generate token"})
	}

	return c.JSON(fiber.Map{
		"token": token,
		"role":  res.Role,
		"user": fiber.Map{
			"id":        res.ProctorID,
			"username":  res.Username,
			"role":      res.Role,
			"tenant_id": info.TenantID,
		},
	})
}

// HandleMyProctorSessions — sesi yang di-assign ke proctor yang login
func (h *CBTHandler) HandleMyProctorSessions(c *fiber.Ctx) error {
	proctorID, _ := c.Locals("userID").(string)
	if proctorID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Identity invalid"})
	}

	list, err := h.proctorUC.ListMySessions(c.Context(), proctorID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "data": list, "count": len(list)})
}

// HandleAssignProctor — admin assign proctor ke sesi
type AssignProctorRequest struct {
	ProctorID string `json:"proctor_id"`
	SessionID string `json:"session_id"`
	ClassName string `json:"class_name,omitempty"`
}

func (h *CBTHandler) HandleAssignProctor(c *fiber.Ctx) error {
	var req AssignProctorRequest
	if err := c.BodyParser(&req); err != nil || req.ProctorID == "" || req.SessionID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "proctor_id & session_id wajib"})
	}

	adminID, _ := c.Locals("userID").(string)
	err := h.proctorUC.Assign(c.Context(), &schedulingDomain.ProctorAssignment{
		ProctorID:  req.ProctorID,
		SessionID:  req.SessionID,
		ClassName:  req.ClassName,
		AssignedBy: adminID,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "message": "Proctor berhasil di-assign"})
}

func (h *CBTHandler) HandleListProctors(c *fiber.Ctx) error {
	list, err := h.proctorUC.ListAll(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "data": list})
}

// HandleUnlockParticipant — proctor/admin unlock siswa
type UnlockRequest struct {
	ExamID        string `json:"exam_id"`
	ParticipantID string `json:"participant_id"`
}

func (h *CBTHandler) HandleUnlockParticipant(c *fiber.Ctx) error {
	var req UnlockRequest
	if err := c.BodyParser(&req); err != nil || req.ExamID == "" || req.ParticipantID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "exam_id & participant_id wajib"})
	}

	// Proctor hanya bisa unlock session yang dia awasi
	userID, _ := c.Locals("userID").(string)
	role, _ := c.Locals("role").(string)

	if role == "PROCTOR" || role == "TEACHER" {
		// Ambil session dari examID — simple: cek proctor di-assign ke salah satu session exam ini
		if h.sessionUC != nil {
			if sess, _ := h.sessionUC.GetActiveSessionByExam(c.Context(), req.ExamID); sess != nil {
				ok, _ := h.proctorUC.IsAssigned(c.Context(), userID, sess.ID)
				if !ok {
					return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
						"error": "Anda tidak ditugaskan mengawasi ujian ini",
					})
				}
			}
		}
	}

	if err := h.proctoringUC.UnlockParticipant(c.Context(), req.ExamID, req.ParticipantID, role); err != nil {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"status": "ok", "message": "Peserta berhasil di-unlock"})
}

// ============================================
// D3: Participant Dashboard
// ============================================

func (h *CBTHandler) HandleParticipantDashboard(c *fiber.Ctx) error {
	participantID, _ := c.Locals("userID").(string)
	if participantID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Identity invalid"})
	}

	dash, err := h.examUC.GetDashboard(c.Context(), participantID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	// Enrich dengan payment gate
	if h.paymentUC != nil {
		nisn, _ := h.examUC.GetParticipantNISN(c.Context(), participantID)
		if nisn != "" {
			blocked, reason, _ := h.paymentUC.IsBlocked(c.Context(), nisn)
			if blocked {
				for i := range dash.Scheduled {
					dash.Scheduled[i].Blocked = true
					dash.Scheduled[i].BlockedReason = reason
				}
				for i := range dash.Makeup {
					dash.Makeup[i].Blocked = true
					dash.Makeup[i].BlockedReason = reason
				}
			}
		}
	}

	return c.JSON(fiber.Map{"status": "ok", "data": dash})
}

// ============================================
// D3: Payment Gate (Admin)
// ============================================

type PaymentBlockRequest struct {
	NISN   string `json:"nisn"`
	Reason string `json:"reason"`
	Note   string `json:"note,omitempty"`
}

func (h *CBTHandler) HandleBlockPayment(c *fiber.Ctx) error {
	var req PaymentBlockRequest
	if err := c.BodyParser(&req); err != nil || req.NISN == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "nisn wajib"})
	}
	adminID, _ := c.Locals("userID").(string)
	if err := h.paymentUC.Block(c.Context(), req.NISN, req.Reason, adminID, req.Note); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "message": "Siswa diblokir"})
}

func (h *CBTHandler) HandleUnblockPayment(c *fiber.Ctx) error {
	var req PaymentBlockRequest
	if err := c.BodyParser(&req); err != nil || req.NISN == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "nisn wajib"})
	}
	adminID, _ := c.Locals("userID").(string)
	if err := h.paymentUC.Unblock(c.Context(), req.NISN, adminID, req.Note); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "message": "Siswa di-unblock"})
}

func (h *CBTHandler) HandleListBlockedPayments(c *fiber.Ctx) error {
	list, err := h.paymentUC.ListBlocked(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "data": list, "count": len(list)})
}

// ============================================
// D3: Makeup manual approve
// ============================================

type ApproveMakeupRequest struct {
	ParticipantID string `json:"participant_id"`
	SessionID     string `json:"session_id"`
	Reason        string `json:"reason"`
}

func (h *CBTHandler) HandleApproveMakeup(c *fiber.Ctx) error {
	var req ApproveMakeupRequest
	if err := c.BodyParser(&req); err != nil || req.ParticipantID == "" || req.SessionID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "participant_id & session_id wajib"})
	}
	adminID, _ := c.Locals("userID").(string)

	db, ok := h.examUC.GetExamDB()
	if !ok {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "DB tidak tersedia"})
	}

	if err := cbtUC.AssignMakeupManual(c.Context(), db.DB, req.ParticipantID, req.SessionID, adminID, req.Reason); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "message": "Peserta diizinkan ikut susulan"})
}

func (h *CBTHandler) HandleDashboardStats(c *fiber.Ctx) error {
	examDB, ok := h.examUC.GetExamDB()
	if !ok {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "DB tidak tersedia"})
	}

	ctx := c.Context()
	var totalExams, totalParticipants, activeSessions, completedExams, totalQuestions int

	periodID := c.Query("academic_period_id")
	tenantID, _ := c.Locals("tenant_id").(string)
	if tenantID == "" {
		tenantID = "default"
	}

	// 1. Total Ujian
	qExams := `SELECT COUNT(*) FROM exams WHERE tenant_id = ?`
	argsExams := []interface{}{tenantID}
	if periodID != "" {
		qExams += ` AND academic_period_id = ?`
		argsExams = append(argsExams, periodID)
	}
	_ = examDB.DB.QueryRowContext(ctx, qExams, argsExams...).Scan(&totalExams)

	// 2. Total Peserta (eligible_participants)
	qParts := `SELECT COUNT(*) FROM eligible_participants WHERE tenant_id = ?`
	argsParts := []interface{}{tenantID}
	if periodID != "" {
		qParts += ` AND exam_id IN (SELECT id FROM exams WHERE academic_period_id = ?)`
		argsParts = append(argsParts, periodID)
	}
	_ = examDB.DB.QueryRowContext(ctx, qParts, argsParts...).Scan(&totalParticipants)

	// 3. Sesi Aktif
	qActive := `SELECT COUNT(*) FROM exam_sessions WHERE tenant_id = ? AND start_time <= datetime('now') AND end_time > datetime('now') AND status != 'CLOSED'`
	argsActive := []interface{}{tenantID}
	if periodID != "" {
		qActive += ` AND exam_id IN (SELECT id FROM exams WHERE academic_period_id = ?)`
		argsActive = append(argsActive, periodID)
	}
	_ = examDB.DB.QueryRowContext(ctx, qActive, argsActive...).Scan(&activeSessions)

	// 4. Ujian Selesai (exam_results)
	qCompleted := `SELECT COUNT(*) FROM exam_results WHERE status IN ('SUBMITTED','COMPLETED','NEEDS_REVIEW')`
	argsCompleted := []interface{}{}
	if periodID != "" {
		qCompleted += ` AND exam_id IN (SELECT id FROM exams WHERE academic_period_id = ? AND tenant_id = ?)`
		argsCompleted = append(argsCompleted, periodID, tenantID)
	} else {
		qCompleted += ` AND exam_id IN (SELECT id FROM exams WHERE tenant_id = ?)`
		argsCompleted = append(argsCompleted, tenantID)
	}
	_ = examDB.DB.QueryRowContext(ctx, qCompleted, argsCompleted...).Scan(&completedExams)

	// 5. Total Soal (questions)
	qQuestions := `SELECT COUNT(*) FROM questions`
	argsQuestions := []interface{}{}
	if periodID != "" {
		qQuestions += ` WHERE exam_id IN (SELECT id FROM exams WHERE academic_period_id = ? AND tenant_id = ?)`
		argsQuestions = append(argsQuestions, periodID, tenantID)
	} else {
		qQuestions += ` WHERE exam_id IN (SELECT id FROM exams WHERE tenant_id = ?)`
		argsQuestions = append(argsQuestions, tenantID)
	}
	_ = examDB.DB.QueryRowContext(ctx, qQuestions, argsQuestions...).Scan(&totalQuestions)

	return c.JSON(fiber.Map{
		"total_exams":        totalExams,
		"total_participants": totalParticipants,
		"active_sessions":    activeSessions,
		"completed_exams":    completedExams,
		"total_questions":    totalQuestions,
	})
}

// (Untuk stateless JWT, invalidasi token dilakukan di frontend. Jika ada Redis blacklist, bisa ditambahkan di sini).
func (h *CBTHandler) HandleLogout(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "ok", "message": "Logged out successfully"})
}

// HandleStartSession memulai sesi ujian dengan mengubah status menjadi ACTIVE
// dan menerbitkan token baru untuk pengawas.
func (h *CBTHandler) HandleStartSession(c *fiber.Ctx) error {
	sessionID := c.Params("sessionId")
	adminID, _ := c.Locals("userID").(string)
	if adminID == "" {
		adminID = "system"
	}

	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}

	// 1. Update time and status
	if err := uc.SessionRepo.UpdateSessionStartAndStatus(c.Context(), sessionID, "ACTIVE"); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal memulai sesi: " + err.Error()})
	}

	// 2. Rotate Token
	t, err := h.tokenUC.Rotate(c.Context(), sessionID, adminID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal membuat token: " + err.Error()})
	}

	return c.JSON(fiber.Map{"status": "ok", "message": "Sesi dimulai & waktu disesuaikan", "data": t})
}

func (h *CBTHandler) HandlePauseSession(c *fiber.Ctx) error {
	sessionID := c.Params("sessionId")
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}
	if err := uc.SessionRepo.UpdateSessionStatus(c.Context(), sessionID, "PAUSED"); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "message": "Sesi dijeda"})
}

func (h *CBTHandler) HandleResumeSession(c *fiber.Ctx) error {
	sessionID := c.Params("sessionId")
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}
	if err := uc.SessionRepo.UpdateSessionStatus(c.Context(), sessionID, "ACTIVE"); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "message": "Sesi dilanjutkan"})
}

func (h *CBTHandler) HandleEndSession(c *fiber.Ctx) error {
	sessionID := c.Params("sessionId")
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}
	if err := uc.SessionRepo.UpdateSessionStatus(c.Context(), sessionID, "CLOSED"); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "message": "Sesi diakhiri"})
}

func (h *CBTHandler) HandleForceSubmitSession(c *fiber.Ctx) error {
	sessionID := c.Params("sessionId")
	// Ubah status sesi menjadi CLOSED
	if err := h.sessionUC.UpdateSessionStatus(c.Context(), sessionID, "CLOSED"); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"status": "ok", "message": "Sesi diakhiri dan jawaban dipaksa submit"})
}

// ==========================================
// SESSION SYNC & EXTEND HANDLERS (PHASE 1)
// ==========================================

func (h *CBTHandler) HandleSyncSessions(c *fiber.Ctx) error {
	// Ambil Source of Truth dari Context Scope
	academicPeriodID, _ := c.Locals("academic_period_id").(string)
	examMode, _ := c.Locals("exam_mode").(string)

	log.Printf("[SyncSessions] academicPeriodID=%s, examMode=%s", academicPeriodID, examMode)
	if academicPeriodID == "" || examMode == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Missing X-Academic-Period or X-Exam-Mode headers",
		})
	}

	if h.factory == nil {
		return c.Status(500).JSON(fiber.Map{"error": "factory_unavailable"})
	}
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}

	count, err := uc.SessionRepo.SyncSessionsFromSchedule(c.Context(), academicPeriodID, examMode)
	if err != nil {
		log.Printf("[HANDLER] SyncSessions failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{
		"message": "Sinkronisasi sesi berhasil",
		"created": count,
	})
}

func (h *CBTHandler) HandleExtendSession(c *fiber.Ctx) error {
	sessionID := c.Params("sessionId")
	if sessionID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "sessionId wajib"})
	}

	var req struct {
		Minutes int `json:"minutes"`
	}
	if err := c.BodyParser(&req); err != nil || req.Minutes <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid minutes value"})
	}

	if h.factory == nil {
		return c.Status(500).JSON(fiber.Map{"error": "factory_unavailable"})
	}
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}

	if err := uc.SessionRepo.ExtendSession(c.Context(), sessionID, req.Minutes); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"status": "ok", "message": "Waktu sesi diperpanjang"})
}
