package repository

import (
	"reflect"
	"testing"
	"time"

	"github.com/manufacturing-erp/backend/internal/roles/model"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestBuildRoleUpsertUpdate_OmitsImmutableID(t *testing.T) {
	id := primitive.NewObjectID()
	role := model.Role{
		ID:          id,
		Name:        "Admin",
		Permissions: []string{"User.View"},
		CreatedAt:   time.Unix(1, 0).UTC(),
		UpdatedAt:   time.Unix(2, 0).UTC(),
	}

	update := buildRoleUpsertUpdate(role)

	if _, ok := update["_id"]; ok {
		t.Fatalf("expected update to omit _id field, got %v", update)
	}
	if got := update["name"]; got != role.Name {
		t.Fatalf("expected name to be preserved, got %v", got)
	}
	if got := update["permissions"]; !reflect.DeepEqual(got, role.Permissions) {
		t.Fatalf("expected permissions to be preserved, got %v", got)
	}
}
