package users

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/lsprdev/gopher-path/pkg/core"
)

// Controller maps HTTP requests to Service calls.
// It knows about HTTP but not about SQL or business rules.
type Controller struct {
	svc *Service
}

// NewController returns a Controller wrapping the given Service.
func NewController(svc *Service) *Controller {
	return &Controller{svc: svc}
}

// Register handles POST /auth/register
func (c *Controller) Register(ctx *core.Context) error {
	var req CreateRequest
	if err := ctx.Bind(&req); err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, err.Error())
	}
	user, err := c.svc.Register(ctx.StdContext(), &req)
	if err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, err.Error())
	}
	return ctx.JSON(http.StatusCreated, user)
}

// Login handles POST /auth/login
func (c *Controller) Login(ctx *core.Context) error {
	var req LoginRequest
	if err := ctx.Bind(&req); err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, err.Error())
	}
	resp, err := c.svc.Login(ctx.StdContext(), &req)
	if err != nil {
		return ctx.ErrorStatus(http.StatusUnauthorized, err.Error())
	}
	return ctx.JSON(http.StatusOK, resp)
}

// List handles GET /api/v1/users
func (c *Controller) List(ctx *core.Context) error {
	list, err := c.svc.List(ctx.StdContext())
	if err != nil {
		return err
	}
	if list == nil {
		list = []User{}
	}
	return ctx.JSON(http.StatusOK, list)
}

// GetByID handles GET /api/v1/users/{id}
func (c *Controller) GetByID(ctx *core.Context) error {
	id, err := parseID(ctx.Param("id"))
	if err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, "invalid user ID")
	}
	user, err := c.svc.GetByID(ctx.StdContext(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ctx.ErrorStatus(http.StatusNotFound, "user not found")
		}
		return err
	}
	return ctx.JSON(http.StatusOK, user)
}

// Update handles PUT /api/v1/users/{id}
func (c *Controller) Update(ctx *core.Context) error {
	id, err := parseID(ctx.Param("id"))
	if err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, "invalid user ID")
	}
	var req UpdateRequest
	if err := ctx.Bind(&req); err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, err.Error())
	}
	user, err := c.svc.Update(ctx.StdContext(), id, &req)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ctx.ErrorStatus(http.StatusNotFound, "user not found")
		}
		return err
	}
	return ctx.JSON(http.StatusOK, user)
}

// Delete handles DELETE /api/v1/users/{id}
func (c *Controller) Delete(ctx *core.Context) error {
	id, err := parseID(ctx.Param("id"))
	if err != nil {
		return ctx.ErrorStatus(http.StatusBadRequest, "invalid user ID")
	}
	if err := c.svc.Delete(ctx.StdContext(), id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ctx.ErrorStatus(http.StatusNotFound, "user not found")
		}
		return err
	}
	ctx.NoContent(http.StatusNoContent)
	return nil
}

func parseID(s string) (int64, error) {
	return strconv.ParseInt(s, 10, 64)
}
