package tests

import (
	"net/http"
	"testing"

	"arguehub/internal/testkit"
	"arguehub/routes"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestGamificationMutationHandlersRejectNonAdmins(t *testing.T) {
	router := gin.New()
	authed := router.Group("/")
	authed.Use(func(c *gin.Context) {
		c.Set("userID", primitive.NewObjectID())
		c.Set("email", "user@debateai.test")
		c.Next()
	})
	authed.POST("/api/award-badge", routes.AwardBadgeRouteHandler)
	authed.POST("/api/update-score", routes.UpdateScoreRouteHandler)

	rec := perform(router, http.MethodPost, "/api/award-badge", map[string]any{
		"badgeName": "FirstWin",
	}, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("/api/award-badge status = %d, want 403, body = %s", rec.Code, rec.Body.String())
	}

	rec = perform(router, http.MethodPost, "/api/update-score", map[string]any{
		"points": 1000,
		"action": "debate_win",
	}, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("/api/update-score status = %d, want 403, body = %s", rec.Code, rec.Body.String())
	}
}

func TestAdminAwardBadgeRouteRequiresAdminAuth(t *testing.T) {
	router := gin.New()
	routes.SetupAdminRoutes(router, testkit.ConfigPath())

	rec := perform(router, http.MethodPost, "/admin/award-badge", map[string]any{
		"userId":    primitive.NewObjectID().Hex(),
		"badgeName": "FirstWin",
	}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("/admin/award-badge without token status = %d, want 401, body = %s", rec.Code, rec.Body.String())
	}
}
