package handler

import (
	"context"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/gaaavr/taskflow/internal/models"
)

type AuthService interface {
	Register(ctx context.Context, email, password, name string) (string, error)
	Login(ctx context.Context, email, password string) (string, error)
}

type AuthHandler struct {
	svc AuthService
}

func NewAuthHandler(svc AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type tokenResponse struct {
	Token string `json:"token"`
}

// Register godoc
// @Summary  Регистрация пользователя
// @Tags     auth
// @Accept   json
// @Produce  json
// @Param    request body     registerRequest true "данные пользователя"
// @Success  201     {object} tokenResponse
// @Failure  400     {object} models.ErrorResponse
// @Failure  409     {object} models.ErrorResponse
// @Router   /api/v1/register [post]
func (h *AuthHandler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, wrapBind(err))
		return
	}

	token, err := h.svc.Register(c.Request.Context(), req.Email, req.Password, req.Name)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusCreated, tokenResponse{Token: token})
}

// Login godoc
// @Summary  Аутентификация (JWT)
// @Tags     auth
// @Accept   json
// @Produce  json
// @Param    request body     loginRequest true "email и пароль"
// @Success  200     {object} tokenResponse
// @Failure  400     {object} models.ErrorResponse
// @Failure  401     {object} models.ErrorResponse
// @Router   /api/v1/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, wrapBind(err))
		return
	}

	token, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, tokenResponse{Token: token})
}

func wrapBind(err error) error {
	return fmt.Errorf("%w: malformed request body: %v", models.ErrInvalidInput, err)
}
