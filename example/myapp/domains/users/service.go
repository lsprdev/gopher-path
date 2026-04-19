package users

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lsprdev/gopher-path/pkg/auth"
)

// Service holds business logic for the users domain.
// It is injected into Controller and knows nothing about HTTP.
type Service struct {
	repo UserRepository
	jwt  *auth.JWT
}

// NewService creates a Service with the given repository and JWT manager.
func NewService(repo UserRepository, jwt *auth.JWT) *Service {
	return &Service{repo: repo, jwt: jwt}
}

// Register validates the request, hashes the password, and persists the user.
func (s *Service) Register(ctx context.Context, req *CreateRequest) (*User, error) {
	if err := validateCreate(req); err != nil {
		return nil, err
	}
	u := &User{
		Name:     strings.TrimSpace(req.Name),
		Email:    strings.ToLower(strings.TrimSpace(req.Email)),
		Password: hashPassword(req.Password),
	}
	if err := s.repo.Create(ctx, u); err != nil {
		return nil, fmt.Errorf("register: %w", err)
	}
	return u, nil
}

// Login authenticates the user and issues a JWT token on success.
func (s *Service) Login(ctx context.Context, req *LoginRequest) (*LoginResponse, error) {
	u, err := s.repo.FindByEmail(ctx, strings.ToLower(req.Email))
	if err != nil {
		// Deliberately vague to prevent user enumeration.
		return nil, errors.New("invalid credentials")
	}
	if u.Password != hashPassword(req.Password) {
		return nil, errors.New("invalid credentials")
	}
	token, err := s.jwt.Generate(
		fmt.Sprintf("%d", u.ID),
		24*time.Hour,
		map[string]any{"email": u.Email, "name": u.Name},
	)
	if err != nil {
		return nil, fmt.Errorf("login: generate token: %w", err)
	}
	return &LoginResponse{Token: token, User: u}, nil
}

// List returns all users.
func (s *Service) List(ctx context.Context) ([]User, error) {
	return s.repo.FindAll(ctx)
}

// GetByID returns one user.
func (s *Service) GetByID(ctx context.Context, id int64) (*User, error) {
	return s.repo.FindByID(ctx, id)
}

// Update patches the mutable fields of an existing user.
func (s *Service) Update(ctx context.Context, id int64, req *UpdateRequest) (*User, error) {
	u, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name != "" {
		u.Name = strings.TrimSpace(req.Name)
	}
	if req.Email != "" {
		u.Email = strings.ToLower(strings.TrimSpace(req.Email))
	}
	if err := s.repo.Update(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

// Delete removes a user by ID.
func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
}

// hashPassword produces a deterministic SHA-256 hex digest.
// NOTE: for production workloads replace this with bcrypt or argon2id
// (both require importing a third-party package).
func hashPassword(pw string) string {
	sum := sha256.Sum256([]byte(pw))
	return fmt.Sprintf("%x", sum)
}

func validateCreate(req *CreateRequest) error {
	if strings.TrimSpace(req.Name) == "" {
		return errors.New("name is required")
	}
	if strings.TrimSpace(req.Email) == "" {
		return errors.New("email is required")
	}
	if len(req.Password) < 6 {
		return errors.New("password must be at least 6 characters")
	}
	return nil
}
