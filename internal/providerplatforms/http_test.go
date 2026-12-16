package providerplatforms

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/UnlockedLabs/unlocked-contracts/identity"
	"github.com/UnlockedLabs/unlocked-contracts/users"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A failed request's error line names the module, method and path.
func TestHandleErrorLogFields(t *testing.T) {
	oldHooks := logrus.StandardLogger().ReplaceHooks(make(logrus.LevelHooks))
	defer logrus.StandardLogger().ReplaceHooks(oldHooks)
	hook := logtest.NewGlobal()

	r := httptest.NewRequest(http.MethodPut, "/api/things/1", nil)
	w := httptest.NewRecorder()
	handle(func(http.ResponseWriter, *http.Request, sLog) error {
		return errors.New("boom")
	}).ServeHTTP(w, r)

	require.Equal(t, http.StatusInternalServerError, w.Code)
	entry := hook.LastEntry()
	require.NotNil(t, entry)
	assert.Equal(t, logrus.ErrorLevel, entry.Level)
	assert.Equal(t, "providerplatforms", entry.Data["module"])
	assert.Equal(t, http.MethodPut, entry.Data["method"])
	assert.Equal(t, "/api/things/1", entry.Data["path"])
}

// Admins who see every facility, including those at an A location such as
// Central Office, act at the facility they choose, or statewide when they
// choose none. An institution admin always acts at their own facility.
func TestQueryContextFacility(t *testing.T) {
	const own, chosen = 5, 2
	tests := []struct {
		name     string
		claims   identity.Claims
		query    string
		facility uint
	}{
		{"system admin chooses", identity.Claims{Role: users.SystemAdmin, FacilityID: own}, "?facility_id=2", chosen},
		{"department admin chooses", identity.Claims{Role: users.DepartmentAdmin, FacilityID: own}, "?facility_id=2", chosen},
		{"A admin chooses", identity.Claims{Role: users.FacilityAdmin, FacilityID: own, LocationType: users.Admin}, "?facility_id=2", chosen},
		{"A admin with no choice is statewide", identity.Claims{Role: users.FacilityAdmin, FacilityID: own, LocationType: users.Admin}, "", 0},
		{"institution admin keeps their own", identity.Claims{Role: users.FacilityAdmin, FacilityID: own, LocationType: users.Institution}, "?facility_id=2", own},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/provider-platforms"+tt.query, nil)
			r = r.WithContext(identity.NewContext(r.Context(), &tt.claims))
			assert.Equal(t, tt.facility, getQueryContext(r).FacilityID)
		})
	}
}

// The acting user is always the session's user, never the one named in the URL.
func TestQueryContextIgnoresUserIDParam(t *testing.T) {
	const caller = 7
	callers := map[string]identity.Claims{
		"resident": {UserID: caller, Role: users.Student, FacilityID: 1},
		"admin":    {UserID: caller, Role: users.SystemAdmin, FacilityID: 1},
	}
	queries := []string{"", "user_id=8", "user_id=8&user_id=9", "user_id=", "user_id=abc", "user_id=-1", "user_id=0", "user_id=%38"}
	for role, claims := range callers {
		for _, q := range queries {
			t.Run(role+"/"+q, func(t *testing.T) {
				r := httptest.NewRequest(http.MethodGet, "/api/provider-platforms?"+q, nil)
				r = r.WithContext(identity.NewContext(r.Context(), &claims))
				assert.Equal(t, uint(caller), getQueryContext(r).UserID)
			})
		}
	}
}
