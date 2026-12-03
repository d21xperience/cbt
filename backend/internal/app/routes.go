// internal/app/routes.go
package app

import (
	cbtHttp "cbt-engine-service/internal/cbt/delivery/http"
	"cbt-engine-service/internal/config"
	"cbt-engine-service/internal/middleware"
	platformRepo "cbt-engine-service/internal/platform/repository"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"
)

// RegisterRoutes — register semua route dengan scope separation.
//
// Scope:
//   - PLATFORM: /super/*, /auth/super/login  → tanpa tenant
//   - TENANT:   /auth/{admin,exam,proctor}/login, /admin/*, /proctor/*, /exam/*
//     → wajib tenant via RequireTenant()
func RegisterRoutes(app *fiber.App, cfg config.Config, infra *Infrastructure) *cbtHttp.CBTHandler {
	// Global: TenantResolver (OPTIONAL — tidak fail kalau tidak ada tenant)
	app.Use(middleware.TenantResolver(infra.TenantUC, cfg.DefaultTenantSubdomain))
	app.Use(middleware.ContextScope())
	log.Info().Msg("✅ TenantResolver (optional) aktif")

	// Build handler
	handler := newCBTHandler(infra)

	app.Use(middleware.EnsureResponseStatus("/api/v1/cbt/exam/"))

	api := app.Group("/api/v1/cbt")

	// ============================================
	// PLATFORM SCOPE (no tenant required)
	// ============================================
	registerPlatformRoutes(api, handler)

	// ============================================
	// TENANT SCOPE (tenant required)
	// ============================================
	tenantAPI := api.Group("", middleware.RequireTenant())
	registerTenantRoutes(tenantAPI, handler, infra)

	return handler
}

func newCBTHandler(infra *Infrastructure) *cbtHttp.CBTHandler {
	d := infra.HandlerDeps
	// Buat keahlianDB dari PlatformDB (shared platform-level)
	keahlianDB := platformRepo.NewKeahlianDB(infra.PlatformDB)

	handler := cbtHttp.NewCBTHandler(
		d.SchedulingUC,
		d.AdminLoginUC,
		d.ParticipantAuthUC,
		d.CredentialsUC,
		d.ExamUC,
		d.ArchiveUC,
		d.ProctoringUC,
		d.SessionDB,
		d.TokenUC,
		d.ProctorUC,
		d.PaymentUC,
		keahlianDB,
	)

	// Attach factory untuk tenant-scoped handlers (Phase 3A migration path)
	handler.SetFactory(infra.Factory, infra.TenantUC, infra.PlatformUser, infra.PlatformKeahlian, infra.PlatformAdminDB)
	log.Info().Msg("✅ Handler + factory siap")

	return handler
}

// ============================================
// PLATFORM SCOPE
// ============================================
func registerPlatformRoutes(api fiber.Router, handler *cbtHttp.CBTHandler) {
	platformPub := api.Group("/super")

	// ── FASE 2: List schools — sekarang WAJIB auth SUPER_ADMIN
	platformPub.Get("/schools",
		middleware.RequireRole("SUPER_ADMIN"),
		handler.HandleListSchools,
	)
	platformPub.Get("/schools/:slug/config", handler.HandleGetTenantConfig)

	// ── FASE 2: SuperAdmin direct register (register + provision)
	platformPub.Post("/schools/register",
		middleware.RequireRole("SUPER_ADMIN"),
		middleware.RateLimiter(middleware.RateGeneral),
		handler.HandleSuperRegisterSchool,
	)

	// ── FASE 2: Update tenant
	platformPub.Put("/schools/:tenant_id",
		middleware.RequireRole("SUPER_ADMIN"),
		middleware.RateLimiter(middleware.RateGeneral),
		handler.HandleSuperUpdateSchool,
	)

	// ── FASE 2: Suspend / Unsuspend / Sync-lock
	platformPub.Post("/schools/:tenant_id/suspend",
		middleware.RequireRole("SUPER_ADMIN"),
		middleware.RateLimiter(middleware.RateGeneral),
		handler.HandleSuperSuspendSchool,
	)
	platformPub.Post("/schools/:tenant_id/unsuspend",
		middleware.RequireRole("SUPER_ADMIN"),
		middleware.RateLimiter(middleware.RateGeneral),
		handler.HandleSuperUnsuspendSchool,
	)
	platformPub.Post("/schools/:tenant_id/sync-lock",
		middleware.RequireRole("SUPER_ADMIN"),
		middleware.RateLimiter(middleware.RateGeneral),
		handler.HandleSuperSetSyncLock,
	)

	// ── FASE 3: Admin management
	platformPub.Get("/schools/:tenant_id/admins",
		middleware.RequireRole("SUPER_ADMIN"),
		middleware.RateLimiter(middleware.RateGeneral),
		handler.HandleSuperListAdmins,
	)
	platformPub.Post("/schools/:tenant_id/admin/reset-password",
		middleware.RequireRole("SUPER_ADMIN"),
		middleware.RateLimiter(middleware.RateGeneral),
		handler.HandleSuperResetAdminPassword,
	)

	// === NEW BE-P1: Super admin approval queue ===
	platformPub.Get("/schools/pending",
		middleware.RequireRole("SUPER_ADMIN"),
		handler.HandleListPendingSchools,
	)
	platformPub.Post("/schools/:tenant_id/approve",
		middleware.RequireRole("SUPER_ADMIN"),
		handler.HandleApproveSchool,
	)
	platformPub.Post("/schools/:tenant_id/reject",
		middleware.RequireRole("SUPER_ADMIN"),
		handler.HandleRejectSchool,
	)

	// VER-009: Super admin program management (platform-scoped)
	platformPub.Get("/schools/:tenant_id/programs",
		middleware.RequireRole("SUPER_ADMIN"),
		middleware.RateLimiter(middleware.RateGeneral),
		handler.HandleSuperListTenantPrograms,
	)
	platformPub.Post("/schools/:tenant_id/programs/assign",
		middleware.RequireRole("SUPER_ADMIN"),
		middleware.RateLimiter(middleware.RateGeneral),
		handler.HandleSuperAssignProgram,
	)
	platformPub.Post("/schools/:tenant_id/programs/remove",
		middleware.RequireRole("SUPER_ADMIN"),
		middleware.RateLimiter(middleware.RateGeneral),
		handler.HandleSuperRemoveProgram,
	)

	// === Auth platform ===
	authPlatform := api.Group("/auth")
	authPlatform.Post("/super/login",
		middleware.RateLimiter(middleware.RateLogin),
		handler.HandleSuperAdminLogin,
	)

	// === NEW BE-P1 + BE-P2: Public endpoints ===
	public := api.Group("/public")
	public.Post("/schools/register",
		middleware.RateLimiter(middleware.RatePublicRegister),
		handler.HandlePublicRegisterSchool,
	)
	public.Get("/schools",
		middleware.RateLimiter(middleware.RatePublicList),
		handler.HandleListPublicSchools,
	)
	public.Get("/references/bidang-keahlian", handler.HandleListBidangKeahlian)
	public.Get("/references/program-keahlian",
		middleware.RateLimiter(middleware.RatePublicList),
		handler.HandleListProgramKeahlian,
	)
}

// ============================================
// TENANT SCOPE
// ============================================
func registerTenantRoutes(tenantAPI fiber.Router, handler *cbtHttp.CBTHandler, infra *Infrastructure) {
	// ---- Auth tenant ----
	authTenant := tenantAPI.Group("/auth")
	authTenant.Post("/admin/login",
		middleware.RateLimiter(middleware.RateLogin),
		handler.HandleAdminLogin,
	)
	authTenant.Post("/exam/login",
		middleware.RateLimiter(middleware.RateLogin),
		handler.HandleLogin,
	)
	authTenant.Post("/proctor/login",
		middleware.RateLimiter(middleware.RateLogin),
		handler.HandleProctorLogin,
	)

	// QR login: 2 lapis limiter (per-token + per-IP longgar).
	// Massal di balik NAT sekolah tidak saling memblokir; spam 1 token tetap dibatasi.
	authTenant.Post("/qr-login",
		middleware.RateLimiterWithKey(middleware.RateQrLoginToken, middleware.QrLoginTokenKey()),
		middleware.RateLimiterWithKey(middleware.RateQrLoginIP, middleware.IPKey()),
		handler.HandleQrLogin,
	)

        // ── Logout: invalidate token (stateless JWT, frontend clear storage)
        authTenant.Post("/logout", handler.HandleLogout)

	// ---- Admin routes ----
	tenantAPI.Get("/exam-mode", handler.HandleGetExamMode)

	admin := tenantAPI.Group("/admin",
		middleware.RequireRole("ADMIN", "SUPER_ADMIN"),
		middleware.TenantGuard(), // ← NEW
		middleware.RateLimiter(middleware.RateGeneral),
	)
	registerAdminRoutes(admin, handler)

	// ---- Proctor routes ----
	proctor := tenantAPI.Group("/proctor",
		middleware.RequireRole("ADMIN", "PROCTOR", "TEACHER"),
		middleware.TenantGuard(), // ← NEW
	)
	registerProctorRoutes(proctor, handler)

	// ---- Exam routes ----
	exam := tenantAPI.Group("/exam",
		middleware.ExamAuth(infra.Redis),
		middleware.TenantGuard(), // ← NEW
		middleware.RateLimiter(middleware.RateGeneral),
	)
	registerExamRoutes(exam, handler)
}

func registerAdminRoutes(admin fiber.Router, h *cbtHttp.CBTHandler) {

	admin.Get("/dashboard/stats", h.HandleDashboardStats)
	// ===============================================
	// Academic Periods
	admin.Get("/academic-periods", h.HandleListAcademicPeriods)
	admin.Post("/academic-periods", h.HandleCreateAcademicPeriod)
	admin.Post("/academic-periods/:id/activate", h.HandleActivateAcademicPeriod)
	// ===============================================
	// School Profile
	// ===============================================
	admin.Get("/school-profile", h.HandleGetSchoolProfile)
	admin.Put("/school-profile", h.HandleUpdateSchoolProfile)
	// ===============================================
	// Master Exam Types
	admin.Get("/exam-types", h.HandleListExamTypes)
	admin.Post("/exam-types", h.HandleCreateExamType)
	// admin.Get("/exam-types/template", h.HandleExamTypesTemplate)
	// admin.Post("/exam-types/import", h.HandleImportExamTypes)
	admin.Put("/exam-types/:id", h.HandleUpdateExamType)
	admin.Delete("/exam-types/:id", h.HandleDeleteExamType)
	admin.Post("/exam-types/:id/activate", h.HandleActivateExamType)

	// ===============================================
	// PAYMENT
	// ===============================================
	admin.Get("/payments/blocked", h.HandleListBlockedPayments)
	admin.Post("/payments/block", h.HandleBlockPayment)
	admin.Post("/payments/unblock", h.HandleUnblockPayment)
	admin.Post("/makeup/approve", h.HandleApproveMakeup)
	// ===============================================
	// SYNCRON SIAKAD
	// ===============================================
	admin.Post("/sync", h.HandleSync)
	// ===============================================
	// SESSION
	// ===============================================
	admin.Post("/session", h.HandleCreateSession)
	admin.Get("/sessions", h.HandleListSessions)
	admin.Post("/sessions/sync", h.HandleSyncSessions)
	admin.Post("/sessions/:sessionId/extend", h.HandleExtendSession)
	admin.Get("/sessions/:sessionId/token", h.HandleGetCurrentToken)
	admin.Post("/sessions/:sessionId/token/rotate", h.HandleRotateTokenManual)
	admin.Post("/sessions/:sessionId/start", h.HandleStartSession)
	admin.Post("/sessions/:sessionId/pause", h.HandlePauseSession)
	admin.Post("/sessions/:sessionId/resume", h.HandleResumeSession)
	admin.Post("/sessions/:sessionId/end", h.HandleEndSession)
	admin.Post("/sessions/:sessionId/force-submit", h.HandleForceSubmitSession)
	admin.Post("/sessions/:sessionId/start", h.HandleStartSession)
	admin.Post("/sessions/:sessionId/pause", h.HandlePauseSession)
	admin.Post("/sessions/:sessionId/resume", h.HandleResumeSession)
	admin.Post("/sessions/:sessionId/end", h.HandleEndSession)
	admin.Post("/sessions/:sessionId/force-submit", h.HandleForceSubmitSession)

		// Monitoring admin (Fase 1)
		admin.Get("/sessions/:sessionId", h.HandleGetSessionDetail)
		admin.Get("/sessions/:sessionId/participants", h.HandleGetSessionParticipants)
		admin.Get("/sessions/:sessionId/violations", h.HandleGetSessionViolations)
		admin.Get("/sessions/:sessionId/activities", h.HandleGetSessionActivities)
	// ===============================================
	// ARCHIEVE
	// ===============================================
	admin.Post("/archive", h.HandleArchive)

	// ===============================================
	// QUESTIONS
	// ===============================================
	admin.Get("/questions", h.HandleListQuestions)
	admin.Get("/questions/:id", h.HandleGetQuestionByID)
	admin.Post("/questions", h.HandleCreateQuestion)
	admin.Post("/questions/import", h.HandleImportQuestions)
	admin.Put("/questions/:id", h.HandleUpdateQuestion)
	admin.Delete("/questions/:id", h.HandleDeleteQuestion)
	admin.Delete("/exams/:id/questions", h.HandleDeleteQuestionsByExam)
	admin.Get("/questions/template", h.HandleDownloadTemplate)
	// ===============================================
	// CREDETIALS
	// ===============================================
	admin.Post("/credentials/generate", h.HandleGenerateCredentials)
	admin.Get("/credentials/view", h.HandleViewCredentials)

	admin.Get("/proctors", h.HandleListProctors)
	admin.Post("/proctors/assign", h.HandleAssignProctor)
	// VER-007: Master Program Keahlian (self-service admin tenant)
	admin.Post("/program-keahlian/find-or-create", h.HandleFindOrCreateProgram)
	admin.Get("/programs", h.HandleListTenantPrograms)
	admin.Post("/programs/assign", h.HandleAssignTenantProgram)
	admin.Post("/programs/remove", h.HandleRemoveTenantProgram)
	// BCR-1: Master Siswa
	admin.Get("/students", h.HandleListStudents)
	admin.Post("/students", h.HandleCreateStudent)
	admin.Put("/students/:id", h.HandleUpdateStudent)
	admin.Delete("/students/:id", h.HandleDeleteStudent)
	admin.Get("/students/template", h.HandleStudentsTemplate)
	admin.Post("/students/import", h.HandleImportStudents)
	// ===============================================
	// Subject
	// ===============================================
	admin.Get("/subjects", h.HandleListSubjects)
	admin.Post("/subjects", h.HandleCreateSubject)
	admin.Put("/subjects/:id", h.HandleUpdateSubject)
	admin.Delete("/subjects/:id", h.HandleDeleteSubject)
	admin.Get("/subjects/template", h.HandleSubjectsTemplate)
	admin.Post("/subjects/import", h.HandleImportSubjects)
	admin.Get("/subjects/jurusan", h.HandleListTenantJurusan)
	// EXAM SCHEDULE
	admin.Post("/exam-schedules/sync", h.HandleSyncExamSchedules)
	admin.Get("/exam-schedules", h.HandleListExamSchedules)
	admin.Post("/exam-schedules", h.HandleCreateExamSchedule)
	admin.Put("/exam-schedules/:id", h.HandleUpdateExamSchedule)
	admin.Delete("/exam-schedules/:id", h.HandleDeleteExamSchedule)

	admin.Get("/exams", h.HandleListExams)
	admin.Get("/exams/:id", h.HandleGetExam)
	admin.Post("/exams/find-or-create", h.HandleFindOrCreateExam)
	admin.Post("/exam-mode", h.HandleToggleExamMode)
	// LESSON
	admin.Get("/lessons", h.HandleListLessons)
	admin.Post("/lessons", h.HandleCreateLesson)
	admin.Get("/lessons/template", h.HandleLessonsTemplate)
	admin.Post("/lessons/import", h.HandleImportLessons)
	admin.Put("/lessons/:id", h.HandleUpdateLesson)
	admin.Delete("/lessons/:id", h.HandleDeleteLesson)
	// ===============================================
	// TEACHER
	// ===============================================
	admin.Get("/teachers", h.HandleListTeachers)
	admin.Post("/teachers", h.HandleCreateTeacher)
	// Rute statis HARUS di atas rute dinamis (:id) di Fiber
	admin.Get("/teachers/template", h.HandleTeachersTemplate)
	admin.Post("/teachers/import", h.HandleImportTeachers)
	// Rute dinamis
	admin.Put("/teachers/:id", h.HandleUpdateTeacher)
	admin.Post("/teachers/:id/reset-password", h.HandleResetTeacherPassword)
	admin.Delete("/teachers/:id", h.HandleDeleteTeacher)

	// ===============================================
	// ROOMS
	// ===============================================
	admin.Put("/rooms/:id", h.HandleUpdateRoom)
	admin.Delete("/rooms/:id", h.HandleDeleteRoom)
	admin.Get("/rooms", h.HandleListRooms)
	admin.Post("/rooms", h.HandleCreateRoom)
	// ===============================================
	// CLASS
	// ===============================================
	admin.Get("/classes", h.HandleListClasses)
	admin.Post("/classes", h.HandleCreateClass)
	admin.Put("/classes/:id", h.HandleUpdateClass)
	admin.Delete("/classes/:id", h.HandleDeleteClass)
	admin.Get("/classes/template", h.HandleClassesTemplate)
	admin.Post("/classes/import", h.HandleImportClasses)

	// ===============================================
	// BCR-1: Participants (derived)
	// ===============================================
	admin.Get("/participants", h.HandleListParticipants)
	admin.Post("/participants/generate-passwords", h.HandleBulkGeneratePasswords)
	admin.Post("/participants/bulk-update-password", h.HandleBulkUpdatePassword)
	admin.Post("/participants/:id/reset-password", h.HandleResetParticipantPassword)
	admin.Post("/participants/import-external", h.HandleImportExternalCSV)
	admin.Post("/participants/sync-from-siswa", h.HandleSyncParticipantsFromSiswa)
	// ===============================================
	// CARDS
	// ===============================================
	admin.Get("/cards", h.HandleGetExamCards)
	admin.Post("/cards/generate-all", h.HandleGenerateAllCards)
	admin.Post("/cards/:id/mark-printed", h.HandleMarkCardPrinted)
	admin.Post("/cards/:nis/revoke", h.HandleRevokeCard)
	admin.Post("/cards/:nis/reset-device", h.HandleResetDevice)
	admin.Post("/cards/:nis/generate-qr", h.HandleGenerateQrToken)
	// ===============================================
	// CARD SETINGS
	// ===============================================
	admin.Get("/settings/print-preferences", h.HandleGetPrintPreferences)
	admin.Put("/settings/print-preferences", h.HandleUpdatePrintPreferences)
}

func registerProctorRoutes(proctor fiber.Router, h *cbtHttp.CBTHandler) {
	proctor.Get("/sessions", h.HandleMyProctorSessions)
	proctor.Post("/unlock", h.HandleUnlockParticipant)
}

func registerExamRoutes(exam fiber.Router, h *cbtHttp.CBTHandler) {
	exam.Get("/active", h.HandleGetActiveExams)
	exam.Get("/history", h.HandleGetExamHistory)
	exam.Get("/timer", middleware.RequireExamToken(), h.HandleGetTimer)
	exam.Post("/:examId/verify-token",
		middleware.RateLimiter(middleware.RateVerifyToken),
		h.HandleVerifyToken,
	)
	exam.Post("/start", middleware.RequireExamToken(), h.HandleStartExam)
	exam.Post("/answer",
		middleware.RequireExamToken(),
		middleware.RateLimiter(middleware.RateBatchAnswer),
		h.HandleSubmitAnswer,
	)
	exam.Post("/answers/batch",
		middleware.RequireExamToken(),
		middleware.RateLimiter(middleware.RateBatchAnswer),
		h.HandleBatchAnswer,
	)
	exam.Post("/submit",
		middleware.RequireExamToken(),
		middleware.RateLimiter(middleware.RateSubmit),
		h.HandleFinishExam,
	)
	exam.Post("/heartbeat", middleware.RequireExamToken(), h.HandleHeartbeat)
	exam.Post("/telemetry", middleware.RequireExamToken(), h.HandleTelemetry)
	exam.Get("/dashboard", h.HandleParticipantDashboard)
}
