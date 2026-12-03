package http

import (
	"github.com/gofiber/fiber/v2"
)

// HandleGetSessionDetail — GET /admin/sessions/:sessionId
func (h *CBTHandler) HandleGetSessionDetail(c *fiber.Ctx) error {
	sessionID := c.Params("sessionId")
	if sessionID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "sessionId wajib"})
	}

	// Multi-tenant: ambil academic_period_id dari middleware ContextScope
	academicPeriodID, _ := c.Locals("academic_period_id").(string)
	if academicPeriodID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "X-Academic-Period header wajib"})
	}

	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}

	session, err := uc.SessionRepo.GetSessionDetail(c.Context(), sessionID, academicPeriodID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	if session == nil {
		return c.Status(404).JSON(fiber.Map{"error": "session_not_found"})
	}

	return c.JSON(fiber.Map{"status": "ok", "data": session})
}

// HandleGetSessionParticipants — GET /admin/sessions/:sessionId/participants
func (h *CBTHandler) HandleGetSessionParticipants(c *fiber.Ctx) error {
	sessionID := c.Params("sessionId")
	if sessionID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "sessionId wajib"})
	}

	// Multi-tenant: ambil academic_period_id dari middleware ContextScope
	academicPeriodID, _ := c.Locals("academic_period_id").(string)
	if academicPeriodID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "X-Academic-Period header wajib"})
	}

	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}

	participants, err := uc.SessionRepo.GetSessionParticipants(c.Context(), sessionID, academicPeriodID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"status": "ok", "data": participants})
}

// HandleGetSessionViolations — GET /admin/sessions/:sessionId/violations
// Placeholder Fase 2: belum ada tabel violations
func (h *CBTHandler) HandleGetSessionViolations(c *fiber.Ctx) error {
	_ = c.Params("sessionId")
	return c.JSON(fiber.Map{"status": "ok", "data": []map[string]interface{}{}})
}

// HandleGetSessionActivities — GET /admin/sessions/:sessionId/activities
// Placeholder Fase 2: belum ada tabel activities
func (h *CBTHandler) HandleGetSessionActivities(c *fiber.Ctx) error {
	_ = c.Params("sessionId")
	return c.JSON(fiber.Map{"status": "ok", "data": []map[string]interface{}{}})
}
