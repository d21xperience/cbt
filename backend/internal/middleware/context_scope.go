package middleware

import "github.com/gofiber/fiber/v2"

func ContextScope() fiber.Handler {
	return func(c *fiber.Ctx) error {
		if examMode := c.Get("X-Exam-Mode"); examMode != "" {
			c.Locals("exam_mode", examMode)
		}
		if periodID := c.Get("X-Academic-Period"); periodID != "" {
			c.Locals("academic_period_id", periodID)
		}
		return c.Next()
	}
}
