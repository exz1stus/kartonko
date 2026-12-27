package http_integration_tests

import (
	"context"
	"fmt"
	"os"
	"testing"

	"server/internal/access"
	"server/internal/api"
	"server/internal/database"
	"server/internal/discover"
	embeddings "server/internal/embedding"
	"server/internal/integration_tests"
	"server/internal/storage"
	"server/internal/user"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func setupContext(t *testing.T, providers ...discover.Provider) (*TestContext, func()) {
	t.Helper()

	db, err := database.InitGorm(postgres.Open(integration_tests.SharedDSN), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to init gorm: %s", err.Error())
	}
	testStorage := storage.NewMockTestStorage()
	embeddingsClient := embeddings.NewMockEmbeddingsClient()
	app := api.NewApp(db, testStorage, embeddingsClient, providers...)
	api := api.NewAPI(app, "test-secret")
	api.InitRoutes(TestAuthMiddleware(app.UserService), func(c *gin.Context) { c.Next() })

	createTestUsers(t, db, app.UserService)

	ctx := NewTestContext(
		t,
		api.Router(),
		app.UserService,
		app.ImageService,
		app.TagService,
		testStorage,
	)

	ctx.Embeddings = embeddingsClient
	ctx.DB, ctx.App = db, app
	ctx.setupUserID = 1
	ctx.seededTags = make(map[string]struct{})

	return ctx, func() { integration_tests.CleanTestDB(db) }
}

func createTestUsers(t *testing.T, db *gorm.DB, userService user.UserService) {
	t.Helper()

	users := []*user.User{
		{Username: "moderator", Privilege: user.Moderator},
		{Username: "user1", Privilege: user.Unprivileged},
		{Username: "user2", Privilege: user.Unprivileged},
		{Username: "alice", Privilege: user.Unprivileged},
		{Username: "bob", Privilege: user.Unprivileged},
	}

	for _, u := range users {
		// Most tests are about images that everybody sees.
		u.DefaultVisibility = access.Public
		if err := userService.Create(t.Context(), u); err != nil {
			t.Fatalf("failed creating test user %s: %v", u.Username, err)
		}
	}
}

func TestMain(m *testing.M) {
	ctx := context.Background()
	env := integration_tests.FindEnvTestFile()
	fmt.Printf("Test env: %s\n", env)
	os.Setenv("ENV_FILE", env)

	pgContainer := integration_tests.MustRunPostgreSQLContainer(ctx)
	defer pgContainer.Terminate(ctx)

	os.Exit(m.Run())
}
