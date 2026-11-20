package http

import (
	"crypto/subtle"
	"strings"

	"github.com/gofiber/fiber/v3"
)

func tokenArg(tokens []string) string {
	if len(tokens) == 0 {
		return ""
	}
	return tokens[0]
}

func RequireBearerToken(expected string) fiber.Handler {
	return func(c fiber.Ctx) error {
		if expected == "" || c.Path() == "/health" || c.Method() == fiber.MethodOptions {
			return c.Next()
		}
		parts := strings.Fields(c.Get(fiber.HeaderAuthorization))
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") &&
			subtle.ConstantTimeCompare([]byte(parts[1]), []byte(expected)) == 1 {
			return c.Next()
		}
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"detail": "unauthorized"})
	}
}
