package bootstrap

import (
	"context"
	"fmt"

	"github.com/gosaz-dev/ecommerce-example/app"
	"github.com/gosaz-dev/ecommerce-example/app/adminpanel"
	"github.com/gosaz-dev/ecommerce-example/app/auth"
	"github.com/gosaz-dev/ecommerce-example/app/commerce"
	"github.com/gosaz-dev/ecommerce-example/app/storefront"
	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/audit"
	auditmigrations "github.com/gosaz-dev/gosaz/audit/migrations"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/identity"
	"github.com/gosaz-dev/gosaz/identity/backends"
	"github.com/gosaz-dev/gosaz/identity/repository"
	"github.com/gosaz-dev/gosaz/operation"
	"github.com/gosaz-dev/gosaz/server"
)

// Runtime bundles the wired application subsystems for both cmd/server and tests.
type Runtime struct {
	DB        *db.DB
	Identity  *identity.IdentitySystem
	Auth      *commerce.IdentityAuthenticator
	Runner    *operation.Runner
	Commerce  *commerce.Service
	APIRouter *api.Router
	AdminSite *admin.Site
}

// Setup initializes identity, operation.Runner, REST API router, commerce handlers, and admin panel.
func Setup(ctx context.Context, database *db.DB, adminSite *admin.Site) (*Runtime, error) {
	identity.UseUserModel[auth.User]()

	idSys, err := identity.SetupIdentitySystem(database, nil)
	if err != nil {
		return nil, fmt.Errorf("setup identity: %w", err)
	}

	if err := auditmigrations.Migrate(ctx, database); err != nil {
		return nil, fmt.Errorf("migrate audit schema: %w", err)
	}
	sink := audit.NewSQLSink(database)
	runner := operation.NewRunner(database, sink)

	idAuth := commerce.NewIdentityAuthenticator(idSys)
	api.SetDefaultAuthentication(idAuth)

	svc, err := commerce.NewService(database, runner, idSys, idAuth)
	if err != nil {
		return nil, fmt.Errorf("setup commerce service: %w", err)
	}

	apiRouter := api.NewRouter("/api/v1")
	app.RegisterAllOn(apiRouter)

	if adminSite != nil {
		adminSite.SetLoginAuthenticator(backends.NewStaffLoginAuthenticator(
			backends.NewPasswordBackend(repository.NewUserRepository(database)),
		))
		if err := adminpanel.RegisterAll(adminSite, database, runner); err != nil {
			return nil, fmt.Errorf("register admin models: %w", err)
		}
	}

	return &Runtime{
		DB:        database,
		Identity:  idSys,
		Auth:      idAuth,
		Runner:    runner,
		Commerce:  svc,
		APIRouter: apiRouter,
		AdminSite: adminSite,
	}, nil
}

// Mount mounts storefront, identity, generated REST API v1, custom commerce endpoints, ops API, and admin.
func (rt *Runtime) Mount(router *server.Router, adminEnabled bool, adminPath string) {
	storefront.RegisterRoutes(router)
	rt.Identity.RegisterRoutes(router)
	rt.APIRouter.RegisterRoutes(router)
	rt.Commerce.RegisterRoutes(router, rt.APIRouter)
	adminpanel.RegisterOpsAPI(router, rt.DB, rt.Runner)
	if adminEnabled && rt.AdminSite != nil {
		router.Mount(adminPath, rt.AdminSite.Handler())
	}
}
