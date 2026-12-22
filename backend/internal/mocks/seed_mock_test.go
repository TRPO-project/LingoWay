package mocks

import (
	"testing"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"
)

func TestExistingMockModuleRequiresOwnerMaterialAndReadyStatus(t *testing.T) {
	owner, material, other := int64(11), mockMaterialID, int64(22)
	for _, tc := range []struct {
		name     string
		creator  *int64
		source   *int64
		status   models.ModuleStatus
		reusable bool
	}{
		{"published fixture", &owner, &material, models.ModuleReady, true},
		{"catalog module", nil, nil, models.ModuleReady, false},
		{"another user", &other, &material, models.ModuleReady, false},
		{"another material", &owner, &other, models.ModuleReady, false},
		{"missing material", &owner, nil, models.ModuleReady, false},
		{"incomplete module", &owner, &material, models.ModuleDraft, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			module := topics.Module{ID: 900001, CreatedByUserID: tc.creator, MaterialID: tc.source, Status: tc.status}
			err := validateExistingMockModule(module, owner, material)
			if (err == nil) != tc.reusable {
				t.Fatalf("reusable = %v, want %v (err = %v)", err == nil, tc.reusable, err)
			}
		})
	}
}
