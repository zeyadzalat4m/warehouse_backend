package service

import (
	"context"
	"strings"

	"github.com/manufacturing-erp/backend/internal/roles/dto"
	"github.com/manufacturing-erp/backend/internal/roles/model"
	"github.com/manufacturing-erp/backend/internal/roles/repository"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type Service struct {
	repo repository.Repository
}

func New(repo repository.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(ctx context.Context, req dto.CreateRoleRequest) (*model.Role, error) {
	if !allKnownPermissions(req.Permissions) {
		return nil, apperrors.ErrInvalidRequest
	}
	role := &model.Role{
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
		Permissions: unique(req.Permissions),
	}
	if err := s.repo.Create(ctx, role); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, apperrors.ErrConflict
		}
		return nil, err
	}
	return role, nil
}

func (s *Service) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Role, error) {
	role, err := s.repo.FindByID(ctx, id)
	if err == mongo.ErrNoDocuments {
		return nil, apperrors.ErrNotFound
	}
	return role, err
}

func (s *Service) List(ctx context.Context, qp query.Params) ([]model.Role, int64, error) {
	return s.repo.List(ctx, qp)
}

func (s *Service) Update(ctx context.Context, id primitive.ObjectID, req dto.UpdateRoleRequest) error {
	role, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if role.SystemRole {
		return apperrors.ErrForbidden
	}
	patch := bson.M{}
	if req.Name != "" {
		patch["name"] = strings.TrimSpace(req.Name)
	}
	if req.Description != "" {
		patch["description"] = strings.TrimSpace(req.Description)
	}
	if req.Permissions != nil {
		if !allKnownPermissions(req.Permissions) {
			return apperrors.ErrInvalidRequest
		}
		patch["permissions"] = unique(req.Permissions)
	}
	if len(patch) == 0 {
		return apperrors.ErrInvalidRequest
	}
	if err := s.repo.Update(ctx, id, patch); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return apperrors.ErrConflict
		}
		return err
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, id primitive.ObjectID) error {
	role, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if role.SystemRole {
		return apperrors.ErrForbidden
	}
	return s.repo.SoftDelete(ctx, id)
}

func (s *Service) ResolvePermissions(ctx context.Context, roleIDs []primitive.ObjectID) ([]string, []string, error) {
	roles, err := s.repo.FindByIDs(ctx, roleIDs)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	permissions := []string{}
	roleNames := []string{}
	for _, role := range roles {
		roleNames = append(roleNames, role.Name)
		for _, permission := range role.Permissions {
			if !seen[permission] {
				seen[permission] = true
				permissions = append(permissions, permission)
			}
		}
	}
	return roleNames, permissions, nil
}

func allKnownPermissions(permissions []string) bool {
	known := map[string]bool{}
	for _, permission := range DefaultPermissions() {
		known[permission] = true
	}
	for _, permission := range permissions {
		if !known[permission] {
			return false
		}
	}
	return true
}

func unique(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func (s *Service) Seed(ctx context.Context) error {
	for _, role := range DefaultRoles() {
		if err := s.repo.UpsertSystemRole(ctx, role); err != nil {
			return err
		}
	}
	return nil
}

func DefaultRoles() []model.Role {
	all := DefaultPermissions()
	return []model.Role{
		{Name: "Super Admin", Permissions: all},
		{Name: "Admin", Permissions: all},
		{Name: "Factory Manager", Permissions: filter(all, "Manufacturing.", "Inventory.", "Dashboard.", "Reports.")},
		{Name: "Warehouse Manager", Permissions: filter(all, "Inventory.", "Warehouses.", "Dashboard.")},
		{Name: "Accountant", Permissions: filter(all, "Accounts.", "Invoices.", "Payments.", "Reports.")},
		{Name: "Sales Manager", Permissions: filter(all, "Sales.", "Customers.", "Invoices.", "Dashboard.", "Reports.")},
		{Name: "Sales Employee", Permissions: []string{"Sales.Create", "Sales.View", "Sales.SubmitForApproval", "Customers.View", "Invoices.View"}},
		{Name: "Purchasing Manager", Permissions: filter(all, "Purchase.", "Suppliers.", "Products.", "Warehouses.", "Dashboard.", "Reports.")},
		{Name: "Purchasing Employee", Permissions: []string{"Purchase.Create", "Purchase.View", "Suppliers.View", "Products.View", "Warehouses.View"}},
		{Name: "Cashier", Permissions: []string{"Payments.Create", "Payments.View", "Purchase.View", "Suppliers.View", "Products.View", "Warehouses.View", "Invoices.View"}},
		{Name: "Customer Service", Permissions: []string{"Customers.View", "Customers.Edit", "Sales.View"}},
		{Name: "Auditor", Permissions: []string{"Audit.View", "Reports.View", "Dashboard.View"}},
		{Name: "Read Only", Permissions: readOnly(all)},
	}
}

func DefaultPermissions() []string {
	modules := []string{"User", "Sales", "Purchase", "Inventory", "Warehouses", "Manufacturing", "Customers", "Suppliers", "Products", "Invoices", "Payments", "Accounts", "Reports", "Dashboard", "Audit", "Settings", "Notifications"}
	actions := []string{"Create", "Edit", "Delete", "View"}
	out := make([]string, 0, len(modules)*len(actions))
	for _, module := range modules {
		for _, action := range actions {
			out = append(out, module+"."+action)
		}
	}
	return append(out, "Sales.SubmitForApproval", "Sales.Approve")
}

func filter(values []string, prefixes ...string) []string {
	var out []string
	for _, value := range values {
		for _, prefix := range prefixes {
			if strings.HasPrefix(value, prefix) {
				out = append(out, value)
				break
			}
		}
	}
	return out
}

func readOnly(values []string) []string {
	var out []string
	for _, value := range values {
		if strings.HasSuffix(value, ".View") {
			out = append(out, value)
		}
	}
	return out
}
