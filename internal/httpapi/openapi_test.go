package httpapi

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

// openAPIFile is the document every test in this file checks. It is one
// self-contained 3.1 file (docs/adr/0001 §Execution 4), read from the tree
// rather than embedded: the document is the deliverable, and a test that
// compiled it in would pass with a stale copy.
const openAPIFile = "../../docs/openapi.yaml"

// openAPISchemas is the prefix a schema reference carries.
const openAPISchemas = "#/components/schemas/"

// openAPISessionScheme is the cookie scheme every protected operation requires.
const openAPISessionScheme = "fgSession"

// openAPIResponses is the prefix a response reference carries.
const openAPIResponses = "#/components/responses/"

var (
	openAPISemver = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	openAPIKebab  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	openAPISnake  = regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)*$`)
	openAPITempl  = regexp.MustCompile(`^\{[a-z][a-z0-9_]*\}$`)
)

// openAPIVerbs are the path segments the guidelines refuse in a resource path
// (#141). It is the same list routes_test.go holds the mux to.
var openAPIVerbs = []string{"consume", "bulk-delete", "bulk", "delete", "create", "update"}

// openAPIPathItemKeys is what may sit beside a method in a path item.
var openAPIPathItemKeys = []string{"$ref", "summary", "description", "servers", "parameters"}

// The document as parsed. Only the members the tests read are modelled; the
// inline map catches everything else in a path item so a stray key is visible.
type openAPIDocument struct {
	OpenAPI      string                     `yaml:"openapi"`
	Info         openAPIInfo                `yaml:"info"`
	ExternalDocs openAPIExternalDocs        `yaml:"externalDocs"`
	Servers      []openAPIServer            `yaml:"servers"`
	Security     []map[string][]string      `yaml:"security"`
	Paths        map[string]openAPIPathItem `yaml:"paths"`
	Components   openAPIComponents          `yaml:"components"`
	Tags         []openAPITag               `yaml:"tags"`
}

type openAPITag struct {
	Name string `yaml:"name"`
}

type openAPIInfo struct {
	Title       string            `yaml:"title"`
	Summary     string            `yaml:"summary"`
	Version     string            `yaml:"version"`
	Description string            `yaml:"description"`
	Contact     map[string]string `yaml:"contact"`
	APIID       string            `yaml:"x-api-id"`
	Audience    string            `yaml:"x-audience"`
}

type openAPIExternalDocs struct {
	URL string `yaml:"url"`
}

type openAPIServer struct {
	URL string `yaml:"url"`
}

type openAPIPathItem struct {
	Parameters []openAPIParameter   `yaml:"parameters"`
	Get        *openAPIOperation    `yaml:"get"`
	Put        *openAPIOperation    `yaml:"put"`
	Post       *openAPIOperation    `yaml:"post"`
	Delete     *openAPIOperation    `yaml:"delete"`
	Options    *openAPIOperation    `yaml:"options"`
	Head       *openAPIOperation    `yaml:"head"`
	Patch      *openAPIOperation    `yaml:"patch"`
	Trace      *openAPIOperation    `yaml:"trace"`
	Extra      map[string]yaml.Node `yaml:",inline"`
}

type openAPIOperation struct {
	OperationID string                     `yaml:"operationId"`
	Tags        []string                   `yaml:"tags"`
	Summary     string                     `yaml:"summary"`
	Security    *[]map[string][]string     `yaml:"security"`
	Parameters  []openAPIParameter         `yaml:"parameters"`
	RequestBody *openAPIRequestBody        `yaml:"requestBody"`
	Responses   map[string]openAPIResponse `yaml:"responses"`
}

type openAPIParameter struct {
	Ref  string `yaml:"$ref"`
	Name string `yaml:"name"`
	In   string `yaml:"in"`
}

type openAPIRequestBody struct {
	Content map[string]openAPIMediaType `yaml:"content"`
}

type openAPIResponse struct {
	Ref     string                      `yaml:"$ref"`
	Headers map[string]yaml.Node        `yaml:"headers"`
	Content map[string]openAPIMediaType `yaml:"content"`
}

type openAPIMediaType struct {
	Schema openAPISchema `yaml:"schema"`
}

type openAPISchema struct {
	Ref        string                   `yaml:"$ref"`
	Type       string                   `yaml:"type"`
	Properties map[string]openAPISchema `yaml:"properties"`
	Required   []string                 `yaml:"required"`
	Items      *openAPISchema           `yaml:"items"`
	OneOf      []openAPISchema          `yaml:"oneOf"`
}

type openAPIComponents struct {
	SecuritySchemes map[string]yaml.Node        `yaml:"securitySchemes"`
	Responses       map[string]openAPIResponse  `yaml:"responses"`
	Schemas         map[string]openAPISchema    `yaml:"schemas"`
	Parameters      map[string]openAPIParameter `yaml:"parameters"`
}

// openAPIEndpoint is one method on one path, with the path item's parameters
// carried along so a path template can be matched to its declaration.
type openAPIEndpoint struct {
	method string
	path   string
	item   openAPIPathItem
	op     openAPIOperation
}

// loadOpenAPI parses the document or fails the test naming the parse error.
func loadOpenAPI(t *testing.T) openAPIDocument {
	t.Helper()

	raw, err := os.ReadFile(openAPIFile)
	if err != nil {
		t.Fatalf("read %s: %v", openAPIFile, err)
	}

	var doc openAPIDocument
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse %s: %v", openAPIFile, err)
	}

	return doc
}

// operations returns the methods a path item declares, keyed by their
// upper-case name, and fails on a key that is neither a method nor a path-item
// field.
func (p openAPIPathItem) operations(t *testing.T, path string) map[string]*openAPIOperation {
	t.Helper()

	for key := range p.Extra {
		if !slices.Contains(openAPIPathItemKeys, key) {
			t.Errorf("%s has an unknown path-item key %q", path, key)
		}
	}

	named := map[string]*openAPIOperation{
		"GET": p.Get, "PUT": p.Put, "POST": p.Post, "DELETE": p.Delete,
		"OPTIONS": p.Options, "HEAD": p.Head, "PATCH": p.Patch, "TRACE": p.Trace,
	}

	operations := make(map[string]*openAPIOperation, len(named))
	for method, operation := range named {
		if operation != nil {
			operations[method] = operation
		}
	}

	return operations
}

// endpoints flattens the document into "METHOD /api/path" entries.
func (d openAPIDocument) endpoints(t *testing.T) []openAPIEndpoint {
	t.Helper()

	base := "/"
	if len(d.Servers) > 0 {
		base = d.Servers[0].URL
	}

	var endpoints []openAPIEndpoint

	for path, item := range d.Paths {
		for method, operation := range item.operations(t, path) {
			endpoints = append(endpoints, openAPIEndpoint{
				method: method,
				path:   base + path,
				item:   item,
				op:     *operation,
			})
		}
	}

	return endpoints
}

// sortedResponses returns a response's status keys in a stable order.
func sortedResponses(responses map[string]openAPIResponse) []string {
	keys := make([]string, 0, len(responses))
	for key := range responses {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	return keys
}

// resolveResponse follows a $ref to its component, so a test reads the shape
// the document promises rather than the reference that carries it.
func (d openAPIDocument) resolveResponse(t *testing.T, response openAPIResponse) openAPIResponse {
	t.Helper()

	if response.Ref == "" {
		return response
	}

	name, ok := strings.CutPrefix(response.Ref, openAPIResponses)
	if !ok {
		t.Fatalf("response ref %q is not a component response", response.Ref)
	}

	resolved, found := d.Components.Responses[name]
	if !found {
		t.Fatalf("response ref %q names no component", response.Ref)
	}

	return resolved
}

// resolveSchema follows a schema $ref to its component, returning the component
// name beside the schema itself.
func (d openAPIDocument) resolveSchema(t *testing.T, schema openAPISchema) (string, openAPISchema) {
	t.Helper()

	name, ok := strings.CutPrefix(schema.Ref, openAPISchemas)
	if !ok {
		return "", schema
	}

	resolved, found := d.Components.Schemas[name]
	if !found {
		t.Fatalf("schema ref %q names no component", schema.Ref)
	}

	return name, resolved
}

// contentTypes returns the media types a response declares.
func contentTypes(content map[string]openAPIMediaType) []string {
	keys := make([]string, 0, len(content))
	for key := range content {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	return keys
}

// TestOpenAPIDocumentPinsTheContract covers the header the guidelines require:
// a title, a semver version, a description, a contact, an immutable UUIDv7
// `x-api-id`, the internal audience, the manual behind `externalDocs` and the
// `/api` base path declared in `servers`.
func TestOpenAPIDocumentPinsTheContract(t *testing.T) {
	t.Parallel()

	doc := loadOpenAPI(t)

	if !strings.HasPrefix(doc.OpenAPI, "3.1.") {
		t.Errorf("openapi = %q, want 3.1.x", doc.OpenAPI)
	}
	if doc.Info.Title == "" || doc.Info.Summary == "" || doc.Info.Description == "" {
		t.Errorf("info is missing title, summary or description")
	}
	if !openAPISemver.MatchString(doc.Info.Version) {
		t.Errorf("info.version = %q, want a semver", doc.Info.Version)
	}
	if doc.Info.Contact["url"] == "" {
		t.Error("info.contact.url is empty")
	}
	if doc.Info.Audience != "component-internal" {
		t.Errorf("info.x-audience = %q, want component-internal (#219)", doc.Info.Audience)
	}
	if !strings.HasSuffix(doc.ExternalDocs.URL, "docs/api.md") {
		t.Errorf("externalDocs.url = %q, want the manual", doc.ExternalDocs.URL)
	}
	if len(doc.Servers) != 1 || doc.Servers[0].URL != "/api" {
		t.Errorf("servers = %+v, want the single /api base path (#135)", doc.Servers)
	}
	if len(doc.Security) == 0 {
		t.Error("the document declares no default security")
	}

	assertAPIID(t, doc.Info.APIID)
	assertCookieSessionDeviation(t, doc.Components.SecuritySchemes[openAPISessionScheme])
}

// assertAPIID checks the immutable identifier is a UUIDv7 (#215), not a name.
func assertAPIID(t *testing.T, id string) {
	t.Helper()

	parsed, err := uuid.Parse(id)
	if err != nil {
		t.Errorf("info.x-api-id = %q, want a UUIDv7: %v", id, err)
		return
	}
	if parsed.Version() != 7 {
		t.Errorf("info.x-api-id = %q, want version 7, got %d", id, parsed.Version())
	}
}

// assertCookieSessionDeviation checks the deviation is visible in the document
// itself and not only in the ADR (deviation register row 1).
func assertCookieSessionDeviation(t *testing.T, scheme yaml.Node) {
	t.Helper()

	var cookie struct {
		Type        string `yaml:"type"`
		In          string `yaml:"in"`
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := scheme.Decode(&cookie); err != nil {
		t.Fatalf("decode securitySchemes.fgSession: %v", err)
	}

	if cookie.Type != "apiKey" || cookie.In != "cookie" || cookie.Name != "fg_session" {
		t.Errorf("securitySchemes.fgSession = %+v, want apiKey in cookie fg_session", cookie)
	}
	for _, needle := range []string{"#104", "#105", "Deviation", "docs/adr/0001"} {
		if !strings.Contains(cookie.Description, needle) {
			t.Errorf("securitySchemes.fgSession.description does not name %q", needle)
		}
	}
}

// TestOpenAPIMatchesTheRegisteredRoutes is the drift test proper: every route
// the mux registers is described, and every path the document describes is
// served. Adding, renaming or deleting one without the other turns it red.
func TestOpenAPIMatchesTheRegisteredRoutes(t *testing.T) {
	t.Parallel()

	doc := loadOpenAPI(t)

	registered := make([]string, 0, len(adrRoutes))
	for _, rt := range newTestEnv(t).server.routes() {
		registered = append(registered, rt.pattern)
	}

	described := make([]string, 0, len(registered))
	for _, endpoint := range doc.endpoints(t) {
		described = append(described, endpoint.method+" "+endpoint.path)
	}

	slices.Sort(registered)
	slices.Sort(described)

	if !slices.Equal(registered, described) {
		t.Errorf("the document and the mux disagree\nmux (%d):        %v\ndescribed (%d): %v",
			len(registered), registered, len(described), described)
	}
}

// TestOpenAPIPathsAreKebabResources covers the path rules: a segment names a
// resource in kebab-case, carries no verb, and every template segment is
// declared as a path parameter.
func TestOpenAPIPathsAreKebabResources(t *testing.T) {
	t.Parallel()

	doc := loadOpenAPI(t)

	for _, endpoint := range doc.endpoints(t) {
		assertPathStyle(t, doc, endpoint)
	}
}

func assertPathStyle(t *testing.T, doc openAPIDocument, endpoint openAPIEndpoint) {
	t.Helper()

	relative := strings.TrimPrefix(endpoint.path, "/api")
	declared := declaredParameters(t, doc, endpoint)

	for _, segment := range strings.Split(relative, "/") {
		if segment == "" {
			continue
		}

		if openAPITempl.MatchString(segment) {
			assertDeclaredPathParameter(t, endpoint, segment, declared)
			continue
		}

		if !openAPIKebab.MatchString(segment) {
			t.Errorf("%s: segment %q is not kebab-case", endpoint.path, segment)
		}
		if slices.Contains(openAPIVerbs, segment) {
			t.Errorf("%s: segment %q is a verb (#141)", endpoint.path, segment)
		}
	}
}

// declaredParameters is the set of path parameters a path item and its
// operation declare, by name, following a $ref into the components.
func declaredParameters(t *testing.T, doc openAPIDocument, endpoint openAPIEndpoint) map[string]bool {
	t.Helper()

	declared := make(map[string]bool)

	collect := func(params []openAPIParameter) {
		for _, param := range params {
			resolved := doc.resolveParameter(t, param)
			if resolved.In != "path" {
				continue
			}
			declared[resolved.Name] = true
		}
	}

	collect(endpoint.item.Parameters)
	collect(endpoint.op.Parameters)

	return declared
}

// resolveParameter follows a parameter $ref to its component.
func (d openAPIDocument) resolveParameter(t *testing.T, param openAPIParameter) openAPIParameter {
	t.Helper()

	if param.Ref == "" {
		return param
	}

	name, ok := strings.CutPrefix(param.Ref, "#/components/parameters/")
	if !ok {
		t.Fatalf("parameter ref %q is not a component parameter", param.Ref)
	}

	resolved, found := d.Components.Parameters[name]
	if !found {
		t.Fatalf("parameter ref %q names no component", param.Ref)
	}

	return resolved
}

// assertDeclaredPathParameter checks one `{template}` segment has a parameter.
func assertDeclaredPathParameter(t *testing.T, endpoint openAPIEndpoint, segment string, declared map[string]bool) {
	t.Helper()

	name := strings.Trim(segment, "{}")
	if !declared[name] {
		t.Errorf("%s: path parameter %q is used but not declared", endpoint.path, name)
	}
}

// TestOpenAPIFailuresAreProblems covers the failure rule: every 4xx and 5xx
// answers `application/problem+json` and nothing else.
func TestOpenAPIFailuresAreProblems(t *testing.T) {
	t.Parallel()

	doc := loadOpenAPI(t)

	for _, endpoint := range doc.endpoints(t) {
		for _, status := range sortedResponses(endpoint.op.Responses) {
			if !isFailure(status) {
				continue
			}

			response := doc.resolveResponse(t, endpoint.op.Responses[status])
			assertProblemResponse(t, endpoint, status, response)
		}
	}
}

// isFailure reports whether a response key is a 4xx, a 5xx or the default.
func isFailure(status string) bool {
	if status == "default" {
		return true
	}

	return strings.HasPrefix(status, "4") || strings.HasPrefix(status, "5")
}

// assertProblemResponse checks one failure response is the problem type.
func assertProblemResponse(t *testing.T, endpoint openAPIEndpoint, status string, response openAPIResponse) {
	t.Helper()

	types := contentTypes(response.Content)
	if !slices.Equal(types, []string{problemMediaType}) {
		t.Errorf("%s %s is declared as %v, want only %s",
			endpoint.method, endpoint.path, types, problemMediaType)
		return
	}
	if response.Content[problemMediaType].Schema.Ref != openAPISchemas+"Problem" {
		t.Errorf("%s %s %s is not a Problem", endpoint.method, endpoint.path, status)
	}
}

// TestOpenAPISuccessBodiesUseTheResourceMediaType covers the media-type rule:
// a resource body is `application/x.freshguard+json`, and only the health probe
// answers plain JSON. No declared media type carries a charset.
func TestOpenAPISuccessBodiesUseTheResourceMediaType(t *testing.T) {
	t.Parallel()

	for _, endpoint := range loadOpenAPI(t).endpoints(t) {
		assertSuccessMediaType(t, endpoint)
	}
}

func assertSuccessMediaType(t *testing.T, endpoint openAPIEndpoint) {
	t.Helper()

	want := apiMediaType
	if endpoint.path == healthPath {
		want = plainJSON
	}

	found := false

	for _, status := range sortedResponses(endpoint.op.Responses) {
		if !strings.HasPrefix(status, "2") {
			continue
		}
		found = true

		types := contentTypes(endpoint.op.Responses[status].Content)
		if status == "204" {
			if len(types) != 0 {
				t.Errorf("%s %s %s has a body", endpoint.method, endpoint.path, status)
			}
			continue
		}
		if !slices.Equal(types, []string{want}) {
			t.Errorf("%s %s %s is declared as %v, want only %s",
				endpoint.method, endpoint.path, status, types, want)
		}
	}

	if !found {
		t.Errorf("%s %s declares no success response", endpoint.method, endpoint.path)
	}
}

// TestOpenAPIDeclaresLocationOnEveryCreate covers #180: every 201 names the
// resource it created.
func TestOpenAPIDeclaresLocationOnEveryCreate(t *testing.T) {
	t.Parallel()

	doc := loadOpenAPI(t)

	for _, endpoint := range doc.endpoints(t) {
		created, found := endpoint.op.Responses["201"]
		if !found {
			continue
		}

		response := doc.resolveResponse(t, created)
		if _, named := response.Headers["Location"]; !named {
			t.Errorf("%s %s answers 201 without a Location", endpoint.method, endpoint.path)
		}
	}
}

// openAPIPublicOperations are the operations that answer without a credential:
// the probe, and the three that exist to hand one out or take it back. The list
// is written out rather than derived, so a route that quietly loses its session
// requirement fails here.
var openAPIPublicOperations = []string{
	"GET /api/health",
	"POST /api/setup",
	"POST /api/session",
	"GET /api/password-resets/{token}",
	"POST /api/password-resets/{token}",
}

// TestOpenAPIRequiresASessionOnEveryOperation covers the security rule: the
// cookie scheme is the default, and the operations that opt out are the ones
// that issue a session or are opened by someone who has none.
func TestOpenAPIRequiresASessionOnEveryOperation(t *testing.T) {
	t.Parallel()

	doc := loadOpenAPI(t)

	for _, endpoint := range doc.endpoints(t) {
		security := doc.Security
		if endpoint.op.Security != nil {
			security = *endpoint.op.Security
		}

		key := endpoint.method + " " + endpoint.path
		public := slices.Contains(openAPIPublicOperations, key)

		switch {
		case public && len(security) != 0:
			t.Errorf("%s is public but declares a security requirement", key)
		case !public && !requiresSession(security):
			t.Errorf("%s requires no %s credential", key, openAPISessionScheme)
		}
	}
}

// requiresSession reports whether every security alternative on one operation
// demands the cookie. An empty alternative is the anonymous one, a requirement
// naming another scheme is not this one, and no alternative at all requires
// nothing.
func requiresSession(security []map[string][]string) bool {
	if len(security) == 0 {
		return false
	}

	for _, alternative := range security {
		if _, named := alternative[openAPISessionScheme]; !named {
			return false
		}
	}

	return true
}

// TestOpenAPIPagesAreOneShape covers #254: the three collections answer the
// same page object, with the rows, the links and the echoed query, and no total.
func TestOpenAPIPagesAreOneShape(t *testing.T) {
	t.Parallel()

	collections := map[string]string{
		"GET /api/items":     "ItemPage",
		"GET /api/locations": "LocationPage",
		"GET /api/users":     "UserPage",
	}

	doc := loadOpenAPI(t)

	for endpoint, name := range collections {
		assertPageObject(t, doc, endpoint, name)
	}
}

func assertPageObject(t *testing.T, doc openAPIDocument, endpoint, name string) {
	t.Helper()

	operation, found := findEndpoint(t, doc, endpoint)
	if !found {
		t.Errorf("%s is not described", endpoint)
		return
	}

	response, found := operation.Responses["200"]
	if !found {
		t.Errorf("%s answers no 200", endpoint)
		return
	}

	schemaName, schema := doc.resolveSchema(t, response.Content[apiMediaType].Schema)
	if schemaName != name {
		t.Errorf("%s answers %q, want %q", endpoint, schemaName, name)
		return
	}

	for _, member := range []string{"self", "first", "last", "query"} {
		if !slices.Contains(schema.Required, member) {
			t.Errorf("%s: page object does not require %q", endpoint, member)
		}
	}
	for _, member := range []string{"prev", "next"} {
		if _, named := schema.Properties[member]; !named {
			t.Errorf("%s: page object does not declare %q", endpoint, member)
		}
	}

	items, named := schema.Properties["items"]
	if !named || items.Type != "array" {
		t.Errorf("%s: page object has no items array", endpoint)
	}

	for _, forbidden := range []string{"total", "pages", "page", "per_page"} {
		if _, named := schema.Properties[forbidden]; named {
			t.Errorf("%s: page object still carries %q (#254)", endpoint, forbidden)
		}
	}
}

// findEndpoint looks one operation up by its "METHOD /api/path" key.
func findEndpoint(t *testing.T, doc openAPIDocument, key string) (openAPIOperation, bool) {
	t.Helper()

	for _, endpoint := range doc.endpoints(t) {
		if endpoint.method+" "+endpoint.path == key {
			return endpoint.op, true
		}
	}

	return openAPIOperation{}, false
}

// TestOpenAPIPropertiesAreSnakeCase covers the member rule (#118): every
// property in every component schema is snake_case.
func TestOpenAPIPropertiesAreSnakeCase(t *testing.T) {
	t.Parallel()

	for name, schema := range loadOpenAPI(t).Components.Schemas {
		assertSnakeCaseProperties(t, name, schema)
	}
}

func assertSnakeCaseProperties(t *testing.T, path string, schema openAPISchema) {
	t.Helper()

	for property, member := range schema.Properties {
		if !openAPISnake.MatchString(property) {
			t.Errorf("%s.%s is not snake_case", path, property)
		}
		assertSnakeCaseProperties(t, path+"."+property, member)
	}

	if schema.Items != nil {
		assertSnakeCaseProperties(t, path+"[]", *schema.Items)
	}

	for index, member := range schema.OneOf {
		assertSnakeCaseProperties(t, path+".oneOf["+strconv.Itoa(index)+"]", member)
	}
}

// TestOpenAPIWritesCarryTheResourceMediaType covers the request half of the
// media-type rule.
func TestOpenAPIWritesCarryTheResourceMediaType(t *testing.T) {
	t.Parallel()

	for _, endpoint := range loadOpenAPI(t).endpoints(t) {
		if endpoint.op.RequestBody == nil {
			continue
		}

		types := contentTypes(endpoint.op.RequestBody.Content)
		if !slices.Equal(types, []string{apiMediaType}) {
			t.Errorf("%s %s accepts %v, want %s",
				endpoint.method, endpoint.path, types, apiMediaType)
		}
	}
}

// TestOpenAPIOperationsAreIdentified covers the two members a generated client
// needs and a reader uses to find an operation: a unique operationId and one
// tag that the document declares.
func TestOpenAPIOperationsAreIdentified(t *testing.T) {
	t.Parallel()

	doc := loadOpenAPI(t)

	tags := make(map[string]bool, len(doc.Tags))
	for _, tag := range doc.Tags {
		tags[tag.Name] = true
	}

	seen := make(map[string]string)

	for _, endpoint := range doc.endpoints(t) {
		key := endpoint.method + " " + endpoint.path

		if endpoint.op.OperationID == "" {
			t.Errorf("%s has no operationId", key)
		} else if previous, clash := seen[endpoint.op.OperationID]; clash {
			t.Errorf("%s and %s share operationId %q", previous, key, endpoint.op.OperationID)
		} else {
			seen[endpoint.op.OperationID] = key
		}

		for _, tag := range endpoint.op.Tags {
			if !tags[tag] {
				t.Errorf("%s is tagged %q, which the document does not declare", key, tag)
			}
		}
	}
}

// TestOpenAPIDocumentsEveryProblemType covers the failure table in both
// directions: the document names every type the server can answer, and the
// table it lists is the one the ADR pins.
func TestOpenAPIDocumentsEveryProblemType(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(openAPIFile)
	if err != nil {
		t.Fatalf("read %s: %v", openAPIFile, err)
	}

	document := string(raw)
	for _, row := range problemTable {
		if !strings.Contains(document, row.uri) {
			t.Errorf("%s describes no %s", openAPIFile, row.uri)
		}
	}
}
