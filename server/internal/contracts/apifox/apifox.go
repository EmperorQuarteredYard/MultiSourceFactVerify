// Package apifox builds an Apifox native import file (`.apifox.json`).
//
// The shape below is taken from a real Apifox export, not from documentation
// prose (12 §5.1 previously left this as an open question):
//
//	{ "apifoxProject": "1.0.0",
//	  "info": {...},
//	  "apiCollection": [ {name, parentId, items:[{name, api:{...}}]} ],
//	  "apiTestCaseCollection": [...],
//	  "environments": [...], "projectSetting": {...}, ... }
//
// An `api` carries method/path/parameters/requestBody/responses; its per-API
// test cases live in `api.cases`. Assertions are not a native field — Apifox
// stores them inside a case's post-processors — so our human-readable
// assertions are carried in the case `description` and in a companion file
// (`contract-assertions.json`) that the test script still consumes.
package apifox

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
)

// Project is the top-level native file.
type Project struct {
	ApifoxProject          string          `json:"apifoxProject"`
	Info                   Info            `json:"info"`
	APICollection          []Folder        `json:"apiCollection"`
	SocketCollection       []any           `json:"socketCollection"`
	DocCollection          []any           `json:"docCollection"`
	SchemaCollection       []any           `json:"schemaCollection"`
	APITestCaseCollection  []TestCaseGroup `json:"apiTestCaseCollection"`
	APITestSuiteCollection []any           `json:"apiTestSuiteCollection"`
	Environments           []Environment   `json:"environments"`
	CommonScripts          []any           `json:"commonScripts"`
	DatabaseConnections    []any           `json:"databaseConnections"`
	GlobalVariables        []Variable      `json:"globalVariables"`
	ProjectSetting         ProjectSetting  `json:"projectSetting"`
}

type Info struct {
	Name     string   `json:"name"`
	Version  string   `json:"version,omitempty"`
	MockRule MockRule `json:"mockRule"`
}

type MockRule struct {
	Rules            []any `json:"rules"`
	EnableSystemRule bool  `json:"enableSystemRule"`
}

type Folder struct {
	Name           string `json:"name"`
	ParentID       int    `json:"parentId"`
	ServerID       string `json:"serverId"`
	Description    string `json:"description"`
	PreProcessors  []any  `json:"preProcessors"`
	PostProcessors []any  `json:"postProcessors"`
	Auth           any    `json:"auth"`
	Items          []Item `json:"items"`
}

// Item is either an api or a nested folder.
type Item struct {
	Name string `json:"name"`
	API  *API   `json:"api,omitempty"`
}

// API is one interface definition.
type API struct {
	ID               string       `json:"id"`
	Method           string       `json:"method"`
	Path             string       `json:"path"`
	Parameters       Parameters   `json:"parameters"`
	Auth             any          `json:"auth"`
	CommonParameters CommonParams `json:"commonParameters"`
	Responses        []Response   `json:"responses"`
	ResponseExamples []any        `json:"responseExamples"`
	RequestBody      RequestBody  `json:"requestBody"`
	Description      string       `json:"description"`
	Tags             []string     `json:"tags"`
	Status           string       `json:"status"`
	ServerID         string       `json:"serverId"`
	OperationID      string       `json:"operationId"`
	SourceURL        string       `json:"sourceUrl"`
	Ordering         int          `json:"ordering"`
	Cases            []APICase    `json:"cases"`
	Mocks            []any        `json:"mocks"`
}

type Parameters map[string]any

type CommonParams struct {
	Query  []any `json:"query"`
	Body   []any `json:"body"`
	Cookie []any `json:"cookie"`
	Header []any `json:"header"`
}

type Response struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Code        int    `json:"code"`
	ContentType string `json:"contentType"`
	JSONSchema  any    `json:"jsonSchema,omitempty"`
}

// RequestBody in Apifox's export is either {"type":"none"} or
// {"type":"application/json","jsonSchema":{...}} — the schema is what the
// console renders, so we send the example body as a schema.
type RequestBody struct {
	Type       string `json:"type"`
	Parameters []any  `json:"parameters"`
	JSONSchema any    `json:"jsonSchema,omitempty"`
}

// APICase is one test case hanging off an API (Apifox "用例").
type APICase struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Description    string         `json:"description,omitempty"`
	Parameters     map[string]any `json:"parameters,omitempty"`
	Headers        []any          `json:"headers,omitempty"`
	Body           any            `json:"body,omitempty"`
	ResponseChecks []any          `json:"responseChecks,omitempty"`
}

type TestCaseGroup struct {
	Name     string `json:"name"`
	Children []any  `json:"children"`
	Items    []any  `json:"items"`
}

type Environment struct {
	BaseURL    string            `json:"baseUrl"`
	BaseURLs   map[string]string `json:"baseUrls"`
	Parameters map[string]any    `json:"parameters"`
	Variables  []Variable        `json:"variables"`
	Name       string            `json:"name"`
	Type       string            `json:"type"`
	Visibility string            `json:"visibility"`
	Ordering   int               `json:"ordering"`
	ID         string            `json:"id"`
}

type Variable struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type ProjectSetting struct {
	APIStatuses    []string `json:"apiStatuses"`
	Servers        []Server `json:"servers"`
	PreProcessors  []any    `json:"preProcessors"`
	PostProcessors []any    `json:"postProcessors"`
	Auth           any      `json:"auth"`
	ID             string   `json:"id"`
}

type Server struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// CaseSpec is what the generator hands over for one contract.
type CaseSpec struct {
	ContractID     string
	Group          string
	Name           string
	Description    string
	Method         string
	Path           string
	Headers        map[string]string
	Body           any
	ExpectedStatus int
	Assertions     []string
	Pending        bool
}

// Build assembles the native project. IDs are deterministic so regenerating
// produces byte-identical output (the gen test relies on it).
func Build(projectName, baseURL string, specs []CaseSpec) *Project {
	// Group specs by contract group, preserving first-seen order.
	order := make([]string, 0, 8)
	byGroup := map[string][]CaseSpec{}
	for _, s := range specs {
		if _, ok := byGroup[s.Group]; !ok {
			order = append(order, s.Group)
		}
		byGroup[s.Group] = append(byGroup[s.Group], s)
	}
	sort.Strings(order)

	folders := make([]Folder, 0, len(order))
	nextAPIID := 100000
	nextCaseID := 200000
	for _, g := range order {
		items := make([]Item, 0, len(byGroup[g]))
		for _, s := range byGroup[g] {
			nextAPIID++
			api := buildAPI(s, nextAPIID, &nextCaseID)
			items = append(items, Item{Name: s.Name, API: api})
		}
		folders = append(folders, Folder{
			Name: g, ParentID: 0, ServerID: "", Description: g,
			PreProcessors: []any{}, PostProcessors: []any{}, Auth: map[string]any{},
			Items: items,
		})
	}

	return &Project{
		ApifoxProject:    "1.0.0",
		Info:             Info{Name: projectName, MockRule: MockRule{Rules: []any{}, EnableSystemRule: true}},
		APICollection:    folders,
		SocketCollection: []any{}, DocCollection: []any{}, SchemaCollection: []any{},
		APITestCaseCollection:  []TestCaseGroup{{Name: "契约用例", Children: []any{}, Items: []any{}}},
		APITestSuiteCollection: []any{},
		Environments: []Environment{
			{
				BaseURL: baseURL, BaseURLs: map[string]string{"default": baseURL},
				Parameters: map[string]any{},
				Variables: []Variable{
					{Name: "api_key", Value: "ak_live_replace_me"},
					{Name: "jwt", Value: "replace_me"},
					{Name: "admin_token", Value: "replace_me"},
				},
				Name: "本地", Type: "normal", Visibility: "protected", Ordering: 0, ID: "10001",
			},
		},
		CommonScripts: []any{}, DatabaseConnections: []any{}, GlobalVariables: []Variable{},
		ProjectSetting: ProjectSetting{
			APIStatuses:   []string{"developing", "testing", "released", "deprecated"},
			Servers:       []Server{{ID: "default", Name: "默认服务"}},
			PreProcessors: []any{}, PostProcessors: []any{}, Auth: map[string]any{}, ID: "9001",
		},
	}
}

func buildAPI(s CaseSpec, id int, nextCaseID *int) *API {
	headers := make([]any, 0, len(s.Headers))
	keys := make([]string, 0, len(s.Headers))
	for k := range s.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		headers = append(headers, map[string]any{
			"name": k, "value": s.Headers[k], "required": true, "description": "",
		})
	}

	body := RequestBody{Type: "none", Parameters: []any{}}
	if s.Body != nil {
		body = RequestBody{
			Type:       "application/json",
			Parameters: []any{},
			JSONSchema: toSchema(s.Body),
		}
	}

	api := &API{
		ID:               strconv.Itoa(id),
		Method:           lower(s.Method),
		Path:             s.Path,
		Parameters:       Parameters{"query": []any{}},
		Auth:             map[string]any{},
		CommonParameters: CommonParams{Query: []any{}, Body: []any{}, Cookie: []any{}, Header: headers},
		Responses: []Response{{
			ID:          strconv.Itoa(id + 500000),
			Name:        responseName(s.ExpectedStatus),
			Code:        s.ExpectedStatus,
			ContentType: "json",
			JSONSchema:  map[string]any{"type": "object"},
		}},
		ResponseExamples: []any{},
		RequestBody:      body,
		Description:      s.Description,
		Tags:             tagsFor(s),
		Status:           "testing",
		ServerID:         "",
		OperationID:      "",
		SourceURL:        "",
		Ordering:         id,
		Mocks:            []any{},
	}

	// The assertions themselves are not a native Apifox field; they are shown
	// in the case description and also written to contract-assertions.json for
	// the automated suite.
	*nextCaseID++
	api.Cases = []APICase{{
		ID:          strconv.Itoa(*nextCaseID),
		Name:        "默认用例",
		Description: caseDescription(s),
	}}
	return api
}

func tagsFor(s CaseSpec) []string {
	if s.Pending {
		return []string{s.Group, "pending"}
	}
	return []string{s.Group}
}

func responseName(code int) string {
	switch {
	case code >= 200 && code < 300:
		return "成功"
	case code == 0:
		return "事件"
	default:
		return fmt.Sprintf("HTTP %d", code)
	}
}

func caseDescription(s CaseSpec) string {
	out := s.Description
	if len(s.Assertions) > 0 {
		out += "\n\n断言："
		for _, a := range s.Assertions {
			out += "\n- " + a
		}
	}
	if s.Pending {
		out += "\n\n[pending] 该契约标记为待实现。"
	}
	return out
}

// toSchema converts an example value into a loose JSON Schema, which is what
// Apifox renders in its request-body editor.
func toSchema(v any) any {
	switch t := v.(type) {
	case map[string]any:
		props := make(map[string]any, len(t))
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			props[k] = toSchema(t[k])
		}
		return map[string]any{"type": "object", "properties": props}
	case []any:
		var items any = map[string]any{}
		if len(t) > 0 {
			items = toSchema(t[0])
		}
		return map[string]any{"type": "array", "items": items}
	case string:
		return map[string]any{"type": "string", "example": t}
	case bool:
		return map[string]any{"type": "boolean", "example": t}
	case float64:
		return map[string]any{"type": "number", "example": t}
	case nil:
		return map[string]any{"type": "string", "nullable": true}
	default:
		return map[string]any{"type": "string"}
	}
}

// Marshal renders the project with stable formatting.
func Marshal(p *Project) ([]byte, error) {
	var buf []byte
	buf, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(buf, '\n'), nil
}

func lower(s string) string {
	out := []rune(s)
	for i, r := range out {
		if r >= 'A' && r <= 'Z' {
			out[i] = r + 32
		}
	}
	return string(out)
}
