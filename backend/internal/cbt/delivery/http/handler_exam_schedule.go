package http

import (
	"cbt-engine-service/internal/cbt/domain"
	"fmt"
	"log"

	"github.com/gofiber/fiber/v2"
)

func (h *CBTHandler) HandleListExamSchedules(c *fiber.Ctx) error {
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}

	pid := c.Query("academic_period_id")
     if pid == "" {
             pid = c.Query("period_id")
     }

	// Langsung panggil List dengan 2 argumen: context dan pid
	examMode, _ := c.Locals("exam_mode").(string)
	list, errList := uc.ExamScheduleUC.List(c.UserContext(), pid, examMode)
	if errList != nil {
		return c.Status(500).JSON(fiber.Map{"status": "error", "error": "internal_error", "detail": errList.Error()})
	}

	if list == nil {
		list = []domain.ExamSchedule{}
	}

	return c.JSON(fiber.Map{"status": "ok", "data": list, "count": len(list)})
}

func (h *CBTHandler) HandleCreateExamSchedule(c *fiber.Ctx) error {
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}

	var req domain.ExamSchedule
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid_json"})
	}

	res, err := uc.ExamScheduleUC.Create(c.Context(), req)
	if err != nil {
		if err == domain.ErrExamScheduleInvalid {
			return c.Status(400).JSON(fiber.Map{"error": "validation_failed"})
		}
		return c.Status(500).JSON(fiber.Map{"error": "internal_error"})
	}
	return c.Status(201).JSON(fiber.Map{"status": "ok", "data": res})
}

func (h *CBTHandler) HandleUpdateExamSchedule(c *fiber.Ctx) error {
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}

	var req domain.ExamSchedule
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid_json"})
	}

	if _, err := uc.ExamScheduleUC.Update(c.Context(), c.Params("id"), req); err != nil {
		log.Printf("[Handler] UpdateExamSchedule error: %v", err)
		return c.Status(500).JSON(fiber.Map{"status": "error", "error": "internal_error", "detail": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok"})
}

func (h *CBTHandler) HandleDeleteExamSchedule(c *fiber.Ctx) error {
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}
	if err := uc.ExamScheduleUC.Delete(c.Context(), c.Params("id")); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "internal_error"})
	}
	return c.JSON(fiber.Map{"status": "ok"})
}

func (h *CBTHandler) HandleSyncExamSchedules(c *fiber.Ctx) error {
	uc, err := h.factory.Usecases(c.UserContext())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "tenant_db_unavailable"})
	}

	var req struct {
		Mode string `json:"mode"` // "UTS" atau "UAS"
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid_json"})
	}

	periodID := c.Query("period_id")
	if periodID == "" {
		return c.Status(400).JSON(fiber.Map{"error": "period_id_required"})
	}

	inserted, err := uc.ExamScheduleUC.SyncMissingSubjects(c.UserContext(), periodID, req.Mode)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"status": "error", "error": "internal_error", "detail": err.Error()})
	}

	return c.JSON(fiber.Map{
		"status":   "ok",
		"message":  fmt.Sprintf("Berhasil menambahkan %d mata pelajaran baru ke jadwal.", inserted),
		"inserted": inserted,
	})
}
