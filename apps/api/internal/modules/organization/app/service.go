// Package app holds the organization use cases and the ports they need.
package app

import (
	"context"
	"fmt"

	"github.com/bostud/zapys/apps/api/internal/modules/organization/domain"
)

// Repository stores organizations, at most one per owner.
type Repository interface {
	// Insert returns domain.ErrExists if the owner already has one.
	Insert(ctx context.Context, owner domain.OwnerID, s domain.Settings) (domain.Organization, error)
	// ByOwner returns domain.ErrNotFound if the owner has none.
	ByOwner(ctx context.Context, owner domain.OwnerID) (domain.Organization, error)
	// Save writes name and time zone; the currency column is never updated.
	Save(ctx context.Context, o domain.Organization) (domain.Organization, error)
	// Count returns how many organizations there are.
	Count(ctx context.Context) (int64, error)
}

// Service implements the organization use cases.
type Service struct{ repo Repository }

func NewService(repo Repository) *Service { return &Service{repo: repo} }

// Create makes the owner's single organization.
func (s *Service) Create(ctx context.Context, owner domain.OwnerID, in domain.CreateInput) (domain.Organization, error) {
	settings, err := domain.NewSettings(in)
	if err != nil {
		return domain.Organization{}, err
	}
	org, err := s.repo.Insert(ctx, owner, settings)
	if err != nil {
		return domain.Organization{}, fmt.Errorf("create organization: %w", err)
	}
	return org, nil
}

// Get returns the owner's organization or domain.ErrNotFound.
func (s *Service) Get(ctx context.Context, owner domain.OwnerID) (domain.Organization, error) {
	org, err := s.repo.ByOwner(ctx, owner)
	if err != nil {
		return domain.Organization{}, fmt.Errorf("get organization: %w", err)
	}
	return org, nil
}

// Count returns how many organizations there are on the portal.
func (s *Service) Count(ctx context.Context) (int64, error) { return s.repo.Count(ctx) }

// Update changes name and/or time zone of the owner's organization.
func (s *Service) Update(ctx context.Context, owner domain.OwnerID, in domain.UpdateInput) (domain.Organization, error) {
	org, err := s.Get(ctx, owner)
	if err != nil {
		return domain.Organization{}, err
	}
	changed, err := org.Apply(in)
	if err != nil {
		return domain.Organization{}, err
	}
	saved, err := s.repo.Save(ctx, changed)
	if err != nil {
		return domain.Organization{}, fmt.Errorf("update organization: %w", err)
	}
	return saved, nil
}
