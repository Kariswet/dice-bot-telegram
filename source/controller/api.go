package controller

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"rpg-crawler/auth"
	"rpg-crawler/game"
	"rpg-crawler/model"
	"rpg-crawler/service"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

const telegramUserKey = "rpg.telegram_user"

type APIController struct {
	game      *service.Game
	validator *auth.TelegramInitDataValidator
}

func NewAPIRouter(g *service.Game, validator *auth.TelegramInitDataValidator, allowedOrigins []string) *gin.Engine {
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery(), func(c *gin.Context) {
		c.Set("request_start", time.Now())
		c.Next()
	})
	allowedOrigins = normalizeOrigins(allowedOrigins)
	if len(allowedOrigins) > 0 {
		router.Use(cors.New(cors.Config{
			AllowOrigins: allowedOrigins,
			AllowMethods: []string{http.MethodGet, http.MethodPost, http.MethodOptions},
			AllowHeaders: []string{"Origin", "Content-Type", "Accept", "X-Telegram-Init-Data"},
			MaxAge:       12 * time.Hour,
		}))
	}

	api := &APIController{game: g, validator: validator}
	router.GET("/health", api.health)
	router.GET("/swagger/*any", SwaggerHandler())
	v1 := router.Group("/api/v1")
	v1.Use(api.telegramAuth())
	v1.POST("/session", api.createSession)
	v1.GET("/player", api.getPlayer)
	v1.POST("/dungeon/start", api.startDungeon)
	v1.POST("/actions/attack", api.attack)
	v1.POST("/actions/potion", api.potion)
	v1.POST("/actions/escape", api.escape)
	v1.POST("/actions/rest", api.rest)
	return router
}

// @Summary Health check
// @Description Public liveness check for the API process.
// @Tags system
// @Success 200 {object} model.Response
// @Router /health [get]
func (a *APIController) health(c *gin.Context) {
	a.write(c, http.StatusOK, "API is running", gin.H{"status": "ok"})
}

func (a *APIController) telegramAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, err := a.validator.Validate(c.GetHeader("X-Telegram-Init-Data"))
		if err != nil {
			a.write(c, http.StatusUnauthorized, "Valid Telegram Mini App init data is required", nil)
			c.Abort()
			return
		}
		c.Set(telegramUserKey, user)
		c.Next()
	}
}

// @Summary Open or resume a player session
// @Description Validates Telegram Mini App initData and creates a player on first use.
// @Tags player
// @Param X-Telegram-Init-Data header string true "Raw Telegram.WebApp.initData"
// @Success 200 {object} model.Response
// @Failure 401 {object} model.Response
// @Failure 500 {object} model.Response
// @Router /api/v1/session [post]
func (a *APIController) createSession(c *gin.Context) {
	user := a.currentUser(c)
	player, created, err := a.game.CreatePlayer(c.Request.Context(), user.ID, user.FirstName)
	if err != nil {
		a.writeInternalError(c)
		return
	}
	message := "Player session resumed"
	if created {
		message = "Player created"
	}
	a.write(c, http.StatusOK, message, player)
}

// @Summary Get the current player
// @Tags player
// @Param X-Telegram-Init-Data header string true "Raw Telegram.WebApp.initData"
// @Success 200 {object} model.Response
// @Failure 401 {object} model.Response
// @Failure 404 {object} model.Response
// @Router /api/v1/player [get]
func (a *APIController) getPlayer(c *gin.Context) {
	player, err := a.game.GetPlayer(c.Request.Context(), a.currentUser(c).ID)
	if err != nil {
		a.writePlayerError(c, err)
		return
	}
	a.write(c, http.StatusOK, "Player loaded", player)
}

// @Summary Start or resume a dungeon encounter
// @Tags dungeon
// @Param X-Telegram-Init-Data header string true "Raw Telegram.WebApp.initData"
// @Success 200 {object} model.Response
// @Failure 401 {object} model.Response
// @Failure 404 {object} model.Response
// @Router /api/v1/dungeon/start [post]
func (a *APIController) startDungeon(c *gin.Context) {
	a.runAction(c, a.game.StartDungeon, "Dungeon state loaded")
}

// @Summary Attack the current enemy
// @Tags actions
// @Param X-Telegram-Init-Data header string true "Raw Telegram.WebApp.initData"
// @Success 200 {object} model.Response
// @Failure 401 {object} model.Response
// @Failure 404 {object} model.Response
// @Router /api/v1/actions/attack [post]
func (a *APIController) attack(c *gin.Context) {
	a.runAction(c, a.game.Attack, "Attack resolved")
}

// @Summary Use a potion
// @Tags actions
// @Param X-Telegram-Init-Data header string true "Raw Telegram.WebApp.initData"
// @Success 200 {object} model.Response
// @Failure 401 {object} model.Response
// @Failure 404 {object} model.Response
// @Router /api/v1/actions/potion [post]
func (a *APIController) potion(c *gin.Context) {
	a.runAction(c, a.game.UsePotion, "Potion action resolved")
}

// @Summary Escape from the dungeon
// @Tags actions
// @Param X-Telegram-Init-Data header string true "Raw Telegram.WebApp.initData"
// @Success 200 {object} model.Response
// @Failure 401 {object} model.Response
// @Failure 404 {object} model.Response
// @Router /api/v1/actions/escape [post]
func (a *APIController) escape(c *gin.Context) {
	a.runAction(c, a.game.Escape, "Escape action resolved")
}

// @Summary Rest outside the dungeon
// @Tags actions
// @Param X-Telegram-Init-Data header string true "Raw Telegram.WebApp.initData"
// @Success 200 {object} model.Response
// @Failure 401 {object} model.Response
// @Failure 404 {object} model.Response
// @Router /api/v1/actions/rest [post]
func (a *APIController) rest(c *gin.Context) {
	a.runAction(c, a.game.Rest, "Rest action resolved")
}

func (a *APIController) runAction(c *gin.Context, action func(context.Context, int64) (game.Outcome, error), message string) {
	outcome, err := action(c.Request.Context(), a.currentUser(c).ID)
	if err != nil {
		a.writePlayerError(c, err)
		return
	}
	a.write(c, http.StatusOK, message, outcome)
}

func (a *APIController) currentUser(c *gin.Context) auth.TelegramUser {
	user, _ := c.Get(telegramUserKey)
	return user.(auth.TelegramUser)
}

func (a *APIController) writePlayerError(c *gin.Context, err error) {
	if errors.Is(err, service.ErrPlayerNotFound) {
		a.write(c, http.StatusNotFound, "Player does not exist; open a session first", nil)
		return
	}
	a.writeInternalError(c)
}

func (a *APIController) writeInternalError(c *gin.Context) {
	a.write(c, http.StatusInternalServerError, "Internal server error", nil)
}

func (a *APIController) write(c *gin.Context, status int, message string, data any) {
	c.JSON(status, model.Response{
		Metadata: model.MetadataResponse{Status: status < 400, Message: message, TimeExecution: time.Since(requestStart(c)).String()},
		Data:     data,
	})
}

func requestStart(c *gin.Context) time.Time {
	if started, ok := c.Get("request_start"); ok {
		if value, valid := started.(time.Time); valid {
			return value
		}
	}
	return time.Now()
}

func normalizeOrigins(origins []string) []string {
	clean := make([]string, 0, len(origins))
	for _, origin := range origins {
		if value := strings.TrimSpace(origin); value != "" {
			clean = append(clean, value)
		}
	}
	return clean
}
