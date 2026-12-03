package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func createLocationHTTP(t *testing.T, env *testEnv, cookie *http.Cookie, body map[string]any) locationResponse {
	t.Helper()

	rec := env.send(t, request{
		method:  http.MethodPost,
		path:    "/api/locations",
		body:    body,
		cookie:  cookie,
		headers: itemOrigin,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /locations = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	return decodeBody[locationResponse](t, rec)
}

func listLocationsHTTP(t *testing.T, env *testEnv, cookie *http.Cookie) locationsResponse {
	t.Helper()

	rec := env.send(t, request{
		method: http.MethodGet,
		path:   "/api/locations",
		cookie: cookie,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /locations = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	return decodeBody[locationsResponse](t, rec)
}

func TestCreateLocationHTTP(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	root := createLocationHTTP(t, env, cookie, map[string]any{
		"name":                   " Kitchen ",
		"description":            " Main shelf ",
		"expiration_notify_days": 3,
		"parent_id":              nil,
	})
	if root.Name != "Kitchen" || root.Description != "Main shelf" || root.ExpirationNotifyDays != 3 {
		t.Errorf("root = %+v, want the trimmed values", root)
	}
	if root.Parent != nil {
		t.Errorf("root parent = %+v, want null", root.Parent)
	}

	child := createLocationHTTP(t, env, cookie, map[string]any{
		"name":      "Fridge",
		"parent_id": root.ID,
	})
	if child.Parent == nil || child.Parent.ID != root.ID || child.Parent.Name != "Kitchen" {
		t.Errorf("child parent = %+v, want the kitchen ref", child.Parent)
	}

	unauthorized := env.send(t, request{
		method: http.MethodPost,
		path:   "/api/locations",
		body:   map[string]any{"name": "Fridge"},
	})
	if unauthorized.Code != http.StatusUnauthorized {
		t.Errorf("POST /locations without a session = %d, want 401", unauthorized.Code)
	}
}

func TestUpdateAndDeleteLocationHTTP(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	root := createLocationHTTP(t, env, cookie, map[string]any{"name": "Kitchen"})
	child := createLocationHTTP(t, env, cookie, map[string]any{
		"name":      "Fridge",
		"parent_id": root.ID,
	})

	patch := env.send(t, request{
		method: http.MethodPatch,
		path:   "/api/locations/" + child.ID,
		body: map[string]any{
			"name":      "Fridge door",
			"parent_id": nil,
		},
		cookie:  cookie,
		headers: itemOrigin,
	})
	if patch.Code != http.StatusOK {
		t.Fatalf("PATCH /locations/{id} = %d, want 200: %s", patch.Code, patch.Body.String())
	}
	patched := decodeBody[locationResponse](t, patch)
	if patched.Name != "Fridge door" || patched.Parent != nil {
		t.Errorf("patched = %+v, want the new name and no parent", patched)
	}

	deleted := env.send(t, request{
		method:  http.MethodDelete,
		path:    "/api/locations/" + child.ID,
		cookie:  cookie,
		headers: itemOrigin,
	})
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("DELETE /locations/{id} = %d, want 204: %s", deleted.Code, deleted.Body.String())
	}

	list := listLocationsHTTP(t, env, cookie)
	if len(list.Items) != 1 || list.Items[0].ID != root.ID {
		t.Errorf("locations = %+v, want only the root", list.Items)
	}
}

func TestUnknownLocationHTTP(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	for _, method := range []string{http.MethodPatch, http.MethodDelete} {
		missing := env.send(t, request{
			method:  method,
			path:    "/api/locations/loc-missing",
			body:    map[string]any{"name": "Missing"},
			cookie:  cookie,
			headers: itemOrigin,
		})
		if missing.Code != http.StatusNotFound {
			t.Errorf("%s missing location = %d, want 404", method, missing.Code)
			continue
		}
		if got := decodeProblem(t, missing).Type; got != problemNotFound.uri() {
			t.Errorf("%s type = %q, want %q", method, got, problemNotFound.uri())
		}
	}
}

func TestLocationValidationProblem(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	blank := env.send(t, request{
		method:  http.MethodPost,
		path:    "/api/locations",
		body:    map[string]any{"name": "  "},
		cookie:  cookie,
		headers: itemOrigin,
	})
	if blank.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank name = %d, want 422: %s", blank.Code, blank.Body.String())
	}
	if body := decodeProblem(t, blank); ruleFor(body, "name") != "required" {
		t.Errorf("violations = %+v, want name:required", body.Violations)
	}

	unknownParent := env.send(t, request{
		method: http.MethodPost,
		path:   "/api/locations",
		body: map[string]any{
			"name":      "Fridge",
			"parent_id": "loc-missing",
		},
		cookie:  cookie,
		headers: itemOrigin,
	})
	if unknownParent.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown parent = %d, want 422: %s", unknownParent.Code, unknownParent.Body.String())
	}
	if body := decodeProblem(t, unknownParent); ruleFor(body, "parent_id") != "exists" {
		t.Errorf("violations = %+v, want parent_id:exists", body.Violations)
	}

	root := createLocationHTTP(t, env, cookie, map[string]any{"name": "Kitchen"})
	child := createLocationHTTP(t, env, cookie, map[string]any{
		"name":      "Fridge",
		"parent_id": root.ID,
	})

	cycle := env.send(t, request{
		method:  http.MethodPatch,
		path:    "/api/locations/" + root.ID,
		body:    map[string]any{"parent_id": child.ID},
		cookie:  cookie,
		headers: itemOrigin,
	})
	if cycle.Code != http.StatusUnprocessableEntity {
		t.Fatalf("cycle = %d, want 422: %s", cycle.Code, cycle.Body.String())
	}
	body := decodeProblem(t, cycle)
	if body.Type != problemInvalidInput.uri() || ruleFor(body, "parent_id") != "cycle" {
		t.Errorf("cycle body = %+v, want invalid-input parent_id:cycle", body)
	}
}

func TestLocationDeleteBlockedByBatchesHTTP(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	milkWithOneBatch(t, env, cookie)

	blocked := env.send(t, request{
		method:  http.MethodDelete,
		path:    "/api/locations/loc-fridge",
		cookie:  cookie,
		headers: itemOrigin,
	})
	if blocked.Code != http.StatusConflict {
		t.Fatalf("DELETE populated location = %d, want 409: %s", blocked.Code, blocked.Body.String())
	}

	body := decodeProblem(t, blocked)
	if body.Type != problemLocationHasBatches.uri() {
		t.Errorf("type = %q, want %q", body.Type, problemLocationHasBatches.uri())
	}
	if body.Instance != "/api/locations/loc-fridge" {
		t.Errorf("instance = %q, want the location path", body.Instance)
	}
	if !strings.Contains(body.Detail, "loc-fridge") {
		t.Errorf("detail = %q, want the offending location", body.Detail)
	}

	list := listLocationsHTTP(t, env, cookie)
	if len(list.Items) != 1 || list.Items[0].BatchCount != 1 {
		t.Errorf("locations = %+v, want the fridge with its batch", list.Items)
	}
}
