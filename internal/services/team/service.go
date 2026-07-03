// Package team: команды и приглашения.
package team

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/gaaavr/taskflow/internal/models"
)

type teamStore interface {
	CreateTeamWithOwner(ctx context.Context, name string, ownerID int64) (int64, error)
	ListTeamsByUser(ctx context.Context, userID int64) ([]models.Team, error)
	GetMembership(ctx context.Context, teamID, userID int64) (models.Role, error)
	AddMember(ctx context.Context, teamID, userID int64, role models.Role) error
	TeamExists(ctx context.Context, teamID int64) (bool, error)
	UserExists(ctx context.Context, userID int64) (bool, error)
	GetUserByEmail(ctx context.Context, email string) (models.User, error)
}

type emailClient interface {
	SendInvite(ctx context.Context, email string, teamID int64) error
}

type Service struct {
	store teamStore
	email emailClient
}

func New(store teamStore, email emailClient) *Service {
	return &Service{store: store, email: email}
}

func (s *Service) Create(ctx context.Context, ownerID int64, name string) (models.Team, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return models.Team{}, fmt.Errorf("%w: team name is required", models.ErrInvalidInput)
	}

	id, err := s.store.CreateTeamWithOwner(ctx, name, ownerID)
	if err != nil {
		return models.Team{}, fmt.Errorf("create team: %w", err)
	}

	return models.Team{ID: id, Name: name, CreatedBy: ownerID}, nil
}

func (s *Service) List(ctx context.Context, userID int64) ([]models.Team, error) {
	teams, err := s.store.ListTeamsByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list teams: %w", err)
	}
	return teams, nil
}

type InviteInput struct {
	InviteeID    int64
	InviteeEmail string
	Role         models.Role
}

// Invite: только owner/admin. Письмо шлём best-effort — его сбой не откатывает членство.
func (s *Service) Invite(ctx context.Context, actorID, teamID int64, in InviteInput) error {
	role := in.Role
	if role == "" {
		role = models.RoleMember
	}
	if !role.Valid() || role == models.RoleOwner {
		return fmt.Errorf("%w: role must be admin or member", models.ErrInvalidInput)
	}

	actorRole, err := s.store.GetMembership(ctx, teamID, actorID)
	if err != nil {
		if errors.Is(err, models.ErrNotTeamMember) {
			return models.ErrForbidden
		}
		return fmt.Errorf("get actor membership: %w", err)
	}
	if !actorRole.CanInvite() {
		return fmt.Errorf("%w: only owner/admin can invite", models.ErrForbidden)
	}

	invitee, err := s.resolveInvitee(ctx, in)
	if err != nil {
		return err
	}

	if err = s.store.AddMember(ctx, teamID, invitee.ID, role); err != nil {
		if errors.Is(err, models.ErrAlreadyExists) {
			return fmt.Errorf("%w: user already in team", models.ErrAlreadyExists)
		}
		return fmt.Errorf("add member: %w", err)
	}

	if err = s.email.SendInvite(ctx, invitee.Email, teamID); err != nil {
		slog.Warn("invite email not sent", "team_id", teamID, "user_id", invitee.ID, "err", err)
	}

	return nil
}

func (s *Service) resolveInvitee(ctx context.Context, in InviteInput) (models.User, error) {
	if in.InviteeEmail != "" {
		u, err := s.store.GetUserByEmail(ctx, strings.TrimSpace(strings.ToLower(in.InviteeEmail)))
		if err != nil {
			if errors.Is(err, models.ErrNotFound) {
				return models.User{}, fmt.Errorf("%w: invitee not found", models.ErrNotFound)
			}
			return models.User{}, fmt.Errorf("get invitee by email: %w", err)
		}
		return u, nil
	}

	if in.InviteeID == 0 {
		return models.User{}, fmt.Errorf("%w: invitee id or email required", models.ErrInvalidInput)
	}

	exists, err := s.store.UserExists(ctx, in.InviteeID)
	if err != nil {
		return models.User{}, fmt.Errorf("check invitee: %w", err)
	}
	if !exists {
		return models.User{}, fmt.Errorf("%w: invitee not found", models.ErrNotFound)
	}

	// при инвайте по id email неизвестен — он нужен только для письма
	return models.User{ID: in.InviteeID}, nil
}
