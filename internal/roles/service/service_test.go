package service

import (
	"context"
	"errors"
	"testing"

	"github.com/manufacturing-erp/backend/internal/roles/dto"
	"github.com/manufacturing-erp/backend/internal/roles/model"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestDefaultRolesContainRequiredBusinessRoles(t *testing.T) {
	roles := DefaultRoles()
	required := map[string]bool{
		"Super Admin":         false,
		"Factory Manager":     false,
		"Warehouse Manager":   false,
		"Purchasing Employee": false,
		"Read Only":           false,
	}
	for _, role := range roles {
		if _, ok := required[role.Name]; ok {
			required[role.Name] = true
		}
	}
	for name, found := range required {
		if !found {
			t.Fatalf("missing role %q", name)
		}
	}
}

func TestDefaultPermissionsContainExamples(t *testing.T) {
	permissions := map[string]bool{}
	for _, permission := range DefaultPermissions() {
		permissions[permission] = true
	}
	for _, expected := range []string{"User.Create", "Sales.Create", "Inventory.View", "Reports.View", "Payments.Create"} {
		if !permissions[expected] {
			t.Fatalf("missing permission %q", expected)
		}
	}
}

func TestPurchasingRolesCanSelectPurchaseReferencesAndReviewPayments(t *testing.T) {
	roles := map[string]map[string]bool{}
	for _, role := range DefaultRoles() {
		permissions := map[string]bool{}
		for _, permission := range role.Permissions {
			permissions[permission] = true
		}
		roles[role.Name] = permissions
	}
	for _, roleName := range []string{"Purchasing Manager", "Purchasing Employee"} {
		for _, permission := range []string{"Suppliers.View", "Products.View", "Warehouses.View"} {
			if !roles[roleName][permission] {
				t.Errorf("%s is missing %s", roleName, permission)
			}
		}
	}
	for _, permission := range []string{"Purchase.View", "Suppliers.View", "Products.View", "Warehouses.View"} {
		if !roles["Cashier"][permission] {
			t.Errorf("Cashier is missing %s for supplier payment allocation", permission)
		}
	}
}

func TestCreateRejectsUnknownPermission(t *testing.T) {
	service := New(&fakeRoleRepository{})

	_, err := service.Create(context.Background(), dto.CreateRoleRequest{
		Name:        "Bad Role",
		Permissions: []string{"Inventory.View", "Unknown.DoAnything"},
	})

	if !errors.Is(err, apperrors.ErrInvalidRequest) {
		t.Fatalf("expected ErrInvalidRequest, got %v", err)
	}
}

func TestUpdateRejectsSystemRole(t *testing.T) {
	id := primitive.NewObjectID()
	service := New(&fakeRoleRepository{roles: map[primitive.ObjectID]model.Role{
		id: {ID: id, Name: "Admin", SystemRole: true, Permissions: []string{"User.View"}},
	}})

	err := service.Update(context.Background(), id, dto.UpdateRoleRequest{Name: "Changed"})

	if !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestDeleteRejectsSystemRole(t *testing.T) {
	id := primitive.NewObjectID()
	service := New(&fakeRoleRepository{roles: map[primitive.ObjectID]model.Role{
		id: {ID: id, Name: "Admin", SystemRole: true, Permissions: []string{"User.View"}},
	}})

	err := service.Delete(context.Background(), id)

	if !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

type fakeRoleRepository struct {
	roles map[primitive.ObjectID]model.Role
}

func (r *fakeRoleRepository) Create(_ context.Context, role *model.Role) error {
	if r.roles == nil {
		r.roles = map[primitive.ObjectID]model.Role{}
	}
	role.ID = primitive.NewObjectID()
	r.roles[role.ID] = *role
	return nil
}

func (r *fakeRoleRepository) FindByID(_ context.Context, id primitive.ObjectID) (*model.Role, error) {
	role, ok := r.roles[id]
	if !ok {
		return nil, apperrors.ErrNotFound
	}
	return &role, nil
}

func (r *fakeRoleRepository) FindByIDs(_ context.Context, ids []primitive.ObjectID) ([]model.Role, error) {
	roles := make([]model.Role, 0, len(ids))
	for _, id := range ids {
		if role, ok := r.roles[id]; ok {
			roles = append(roles, role)
		}
	}
	return roles, nil
}

func (r *fakeRoleRepository) List(context.Context, query.Params) ([]model.Role, int64, error) {
	roles := make([]model.Role, 0, len(r.roles))
	for _, role := range r.roles {
		roles = append(roles, role)
	}
	return roles, int64(len(roles)), nil
}

func (r *fakeRoleRepository) Update(_ context.Context, id primitive.ObjectID, patch bson.M) error {
	role := r.roles[id]
	if name, ok := patch["name"].(string); ok {
		role.Name = name
	}
	if permissions, ok := patch["permissions"].([]string); ok {
		role.Permissions = permissions
	}
	r.roles[id] = role
	return nil
}

func (r *fakeRoleRepository) SoftDelete(_ context.Context, id primitive.ObjectID) error {
	delete(r.roles, id)
	return nil
}

func (r *fakeRoleRepository) UpsertSystemRole(_ context.Context, role model.Role) error {
	if r.roles == nil {
		r.roles = map[primitive.ObjectID]model.Role{}
	}
	if role.ID.IsZero() {
		role.ID = primitive.NewObjectID()
	}
	role.SystemRole = true
	r.roles[role.ID] = role
	return nil
}
