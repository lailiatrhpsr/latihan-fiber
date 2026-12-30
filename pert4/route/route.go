package route

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	swagger "github.com/gofiber/swagger"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"latihan-fiber/pert4/app/service"
	"latihan-fiber/pert4/helper"
	"latihan-fiber/pert4/middleware"
)

type Dependencies struct {
	Pool              *pgxpool.Pool
	JWT               *helper.JWTManager
	Permissions       *helper.PermissionSet
	StudentService    *service.StudentService
	AuthService       *service.AuthService
	CourseService     *service.CourseService
	SupervisorService *service.SupervisorService

	// Modul 10: MongoDB dan layanan portofolio mahasiswa.
	Mongo            *mongo.Client
	PortfolioService *service.PortfolioService

	// Modul 11
	NotificationService *service.NotificationService

	// EnableSwagger menyalakan Swagger UI di /swagger. Di production
	// sebaiknya dimatikan: dokumentasi lengkap adalah peta gratis bagi
	// penyerang.
	EnableSwagger bool
}

func Register(app *fiber.App, deps Dependencies) {
	if deps.EnableSwagger {
		// Swagger UI: http://localhost:3000/swagger/index.html
		app.Get("/swagger/*", swagger.HandlerDefault)
	}

	app.Get("/", func(c *fiber.Ctx) error {
		return c.SendString("Hello, World!")
	})

	api := app.Group("/api/v1")

	// --- publik ---
	api.Get("/health", healthCheck(deps.Pool, deps.Mongo))

	// --- autentikasi ---
	auth := api.Group("/auth", middleware.RequireJSON)
	auth.Post("/register", deps.AuthService.Register)
	auth.Post("/login", middleware.LoginRateLimiter(), deps.AuthService.Login)
	auth.Post("/refresh", deps.AuthService.Refresh)
	auth.Post("/logout", deps.AuthService.Logout)
	auth.Get("/me", middleware.RequireAuth(deps.JWT), deps.AuthService.Me)

	students := api.Group("/students",
		middleware.RequireJSON, middleware.RequireAuth(deps.JWT))

	perms := deps.Permissions
	// Hak dapat diputuskan tanpa melihat data -> middleware
	students.Get("/",
		middleware.RequirePermission(perms, "student:list"),
		deps.StudentService.List)
	students.Post("/",
		middleware.RequirePermission(perms, "student:create"),
		deps.StudentService.Create)
	students.Delete("/:id",
		middleware.RequirePermission(perms, "student:delete"),
		deps.StudentService.Delete)

	// Hak bergantung pada kepemilikan data -> diperiksa di service
	students.Get("/:id", deps.StudentService.Get)
	students.Put("/:id", deps.StudentService.Replace)
	students.Patch("/:id", deps.StudentService.Patch)

	// --- portofolio mahasiswa (Modul 10, MongoDB) ---
	// Hak akses bergantung pada kepemilikan data mahasiswa -> diperiksa di
	// service, sama seperti GET/PUT/PATCH /students/:id.
	students.Get("/:id/portfolio", deps.PortfolioService.Get)
	students.Put("/:id/portfolio", deps.PortfolioService.Put)
	students.Post("/:id/portfolio/projects", deps.PortfolioService.AddProject)
	students.Delete("/:id/portfolio/projects/:projectId", deps.PortfolioService.RemoveProject)

	portfolios := api.Group("/portfolios",
		middleware.RequireJSON, middleware.RequireAuth(deps.JWT))
	portfolios.Get("/stats/technologies", deps.PortfolioService.TopTechnologies)

	// --- kelas dan KRS (Modul 9) ---
	courses := api.Group("/courses",
		middleware.RequireJSON, middleware.RequireAuth(deps.JWT))
	// "/mine" HARUS sebelum "/:id".
	courses.Get("/", deps.CourseService.List)
	courses.Get("/mine", deps.CourseService.Mine)
	courses.Get("/:id", deps.CourseService.Get)
	courses.Post("/:id/enroll", deps.CourseService.Enroll)
	courses.Delete("/:id/enroll", deps.CourseService.Drop)
	courses.Patch("/:id",
		middleware.RequirePermission(perms, "course:manage"),
		deps.CourseService.UpdateQuota)

	enrollments := api.Group("/enrollments",
		middleware.RequireJSON, middleware.RequireAuth(deps.JWT))
	enrollments.Post("/swap", deps.CourseService.Swap)

	// --- pembimbing tugas akhir (D.2) ---
	supervisors := api.Group("/supervisors",
		middleware.RequireJSON, middleware.RequireAuth(deps.JWT),
		middleware.RequirePermission(perms, "supervision:manage"))
	supervisors.Post("/:id/assign", deps.SupervisorService.Assign)
	supervisors.Patch("/:id", deps.SupervisorService.UpdateQuota)

	supervisions := api.Group("/supervisions",
		middleware.RequireJSON, middleware.RequireAuth(deps.JWT),
		middleware.RequirePermission(perms, "supervision:manage"))
	supervisions.Post("/switch", deps.SupervisorService.Switch)

	// --- notifikasi (diisi oleh worker, dibaca lewat API) — Modul 11 ---
	notifications := api.Group("/notifications",
		middleware.RequireJSON,
		middleware.RequireAuth(deps.JWT))
	notifications.Get("/mine", deps.NotificationService.Mine)

	admin := api.Group("/admin",
		middleware.RequireJSON,
		middleware.RequireAuth(deps.JWT))
	admin.Get("/queue", middleware.RequirePermission(perms, "queue:monitor"), deps.NotificationService.Monitor)
}

// healthCheck kini memeriksa DUA database. Aplikasi dianggap sehat hanya
// bila keduanya dapat dihubungi, dan pesan kegagalannya menyebut yang mana.
//
// Health godoc
//
// @Summary      Memeriksa server, PostgreSQL, dan MongoDB
// @Tags         health
// @Produce      json
// @Success      200  {object}  model.WebResponse
// @Failure      503  {object}  model.ErrorResponse  "PostgreSQL atau MongoDB tidak dapat dihubungi"
// @Router       /health [get]
func healthCheck(pool *pgxpool.Pool, mongoClient *mongo.Client) fiber.Handler {
	return func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			return helper.ServiceUnavailable("PostgreSQL tidak dapat dihubungi")
		}
		if err := mongoClient.Ping(ctx, nil); err != nil {
			return helper.ServiceUnavailable("MongoDB tidak dapat dihubungi")
		}
		return helper.Success(c, fiber.StatusOK, "server, PostgreSQL, dan MongoDB berjalan", nil)
	}
}
