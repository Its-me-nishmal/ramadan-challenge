package ports

import (
	"context"

	"ramadanchallenge/internal/domain"
)

// VolunteerByPhone is an optional extension on VolunteerRepo for phone-only auth.
type VolunteerByPhone interface {
	ByPhone(ctx context.Context, phone string) (*domain.Volunteer, error)
}

// VolunteerUpdater is an optional extension on VolunteerRepo for approving/rejecting volunteers.
type VolunteerUpdater interface {
	UpdateStatus(ctx context.Context, id, status string) error
}

type CreateMahalInput struct {
	Name       string
	City       string
	State      string
	AdminPhone string
	AdminName  string
}

type UpdateMahalInput struct {
	Name       *string
	City       *string
	State      *string
	AdminPhone *string
	AdminName  *string
	Approved   *bool
}

// MahalAdminManager is an optional extension on MahalDirectory for super-admin mahal management.
type MahalAdminManager interface {
	ListMahals(ctx context.Context) ([]domain.MahalRef, error)
	CreateMahal(ctx context.Context, in CreateMahalInput) (*domain.MahalRef, error)
	UpdateMahal(ctx context.Context, id string, in UpdateMahalInput) (*domain.MahalRef, error)
}
