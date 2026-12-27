package helper

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"

	"latihan-fiber/pert4/app/model"
)
const LocalsAuthUser = "authUser"

func CurrentUser(c *fiber.Ctx) (model.AuthUser, bool) {
	user, ok := c.Locals(LocalsAuthUser).(model.AuthUser)
	return user, ok
}

func RequestID(c *fiber.Ctx) string {
	id, _ := c.Locals("requestid").(string)
	return id
}

// RequestTimeout adalah batas waktu satu request ke database.
const RequestTimeout = 5 * time.Second

// RequestContext membuat context berbatas waktu dari context request Fiber.
// Pemanggil wajib defer cancel().
func RequestContext(c *fiber.Ctx) (context.Context, context.CancelFunc) {
	return context.WithTimeout(c.UserContext(), RequestTimeout)
}