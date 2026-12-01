package http

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/stats"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

type executeFunc[In, Out any] func(context.Context, In) (Out, error)

func (f executeFunc[In, Out]) Execute(ctx context.Context, in In) (Out, error) { return f(ctx, in) }

type publicCase struct {
	name       string
	method     string
	target     string
	pathID     string
	body       string
	ucErr      error
	wantStatus int
	wantBody   string
}

func serveCase(t *testing.T, h http.Handler, tt publicCase) *httptest.ResponseRecorder {
	t.Helper()
	var body io.Reader
	if tt.body != "" {
		body = strings.NewReader(tt.body)
	}
	req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.target, body)
	if tt.pathID != "" {
		req.SetPathValue("id", tt.pathID)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func checkCase(t *testing.T, h http.Handler, tt publicCase) {
	t.Helper()
	rec := serveCase(t, h, tt)
	if diff := cmp.Diff(jsonResponse(t, tt.wantStatus, tt.wantBody), responseOf(t, rec)); diff != "" {
		t.Errorf("response mismatch (-want +got):\n%s", diff)
	}
}

var (
	errPrivate         = errors.New("private database details")
	wantInternalBody   = `{"error":"internal server error"}`
	validationNameErr  = &usecase.FieldError{Field: usecase.FieldName, Err: project.NewValidationError("must not be empty")}
	validationRepoErr  = &usecase.FieldError{Field: usecase.FieldRepoURL, Err: project.NewValidationError("must not be empty")}
	cycleErr           = &project.CycleError{Names: []project.Name{mustName("a"), mustName("b"), mustName("a")}}
	fixedTime          = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	fixedTimeFormatted = "2026-11-30T12:00:00Z"
)

func mustName(s string) project.Name {
	n, err := project.NewName(s)
	if err != nil {
		panic(err)
	}
	return n
}

func TestCreateProductServeHTTP(t *testing.T) {
	id := uuid.New()
	tests := []publicCase{
		{name: "success", body: `{"name":"shop"}`, wantStatus: http.StatusCreated, wantBody: `{"id":"` + id.String() + `","name":"shop"}`},
		{name: "validation", body: `{"name":""}`, ucErr: validationNameErr, wantStatus: http.StatusBadRequest, wantBody: `{"error":"name: must not be empty"}`},
		{name: "name taken", body: `{"name":"shop"}`, ucErr: project.ErrNameTaken, wantStatus: http.StatusConflict, wantBody: `{"error":"product name already exists"}`},
		{name: "malformed body", body: `{`, wantStatus: http.StatusBadRequest, wantBody: `{"error":"invalid request body"}`},
		{name: "unexpected error", body: `{"name":"shop"}`, ucErr: errPrivate, wantStatus: http.StatusInternalServerError, wantBody: wantInternalBody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := executeFunc[usecase.NewProduct, usecase.ProductView](func(_ context.Context, in usecase.NewProduct) (usecase.ProductView, error) {
				if in.Name != "shop" && tt.body != `{"name":""}` {
					t.Errorf("Execute() name = %q, want shop", in.Name)
				}
				return usecase.ProductView{ID: id, Name: "shop"}, tt.ucErr
			})
			tt.method, tt.target = http.MethodPost, "/products"
			checkCase(t, NewCreateProduct(uc), tt)
		})
	}
}

type productListerFunc func(context.Context) ([]usecase.ProductView, error)

func (f productListerFunc) Execute(ctx context.Context) ([]usecase.ProductView, error) { return f(ctx) }

func TestListProductsServeHTTP(t *testing.T) {
	id := uuid.New()
	tests := []struct {
		name  string
		views []usecase.ProductView
		err   error
		want  publicCase
	}{
		{name: "items", views: []usecase.ProductView{{ID: id, Name: "shop"}}, want: publicCase{wantStatus: http.StatusOK, wantBody: `[{"id":"` + id.String() + `","name":"shop"}]`}},
		{name: "summary status", views: []usecase.ProductView{{ID: id, Name: "shop", Status: build.StatusFailed}}, want: publicCase{wantStatus: http.StatusOK, wantBody: `[{"id":"` + id.String() + `","name":"shop","status":"failed"}]`}},
		{name: "empty", want: publicCase{wantStatus: http.StatusOK, wantBody: `[]`}},
		{name: "unexpected error", err: errPrivate, want: publicCase{wantStatus: http.StatusInternalServerError, wantBody: wantInternalBody}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := productListerFunc(func(context.Context) ([]usecase.ProductView, error) { return tt.views, tt.err })
			tt.want.method, tt.want.target = http.MethodGet, "/products"
			checkCase(t, NewListProducts(uc), tt.want)
		})
	}
}

func TestCreateProjectServeHTTP(t *testing.T) {
	id, productID := uuid.New(), uuid.New()
	view := usecase.ProjectView{ID: id, Name: "core", RepoURL: "/repos/core", Branch: "main", ProductID: &productID, DependsOn: []uuid.UUID{}, Weather: stats.WeatherNone}
	wantBody := `{"id":"` + id.String() + `","name":"core","repoUrl":"/repos/core","branch":"main","productId":"` + productID.String() + `","dependsOn":[],"weather":"none","successRate":0,"successCount":0,"failedCount":0,"meanDurationMs":0,"lastPollError":""}`
	tests := []publicCase{
		{name: "success", body: `{"name":"core","repoUrl":"/repos/core","branch":"main","productId":"` + productID.String() + `"}`, wantStatus: http.StatusCreated, wantBody: wantBody},
		{name: "validation", body: `{"name":"core"}`, ucErr: validationRepoErr, wantStatus: http.StatusBadRequest, wantBody: `{"error":"repoUrl: must not be empty"}`},
		{name: "name taken", body: `{"name":"core","repoUrl":"/r"}`, ucErr: project.ErrNameTaken, wantStatus: http.StatusConflict, wantBody: `{"error":"project name already exists"}`},
		{name: "product not found", body: `{"name":"core","repoUrl":"/r"}`, ucErr: project.ErrNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"product not found"}`},
		{name: "invalid product id", body: `{"name":"core","repoUrl":"/r","productId":"nope"}`, wantStatus: http.StatusBadRequest, wantBody: `{"error":"invalid product id"}`},
		{name: "malformed body", body: `{`, wantStatus: http.StatusBadRequest, wantBody: `{"error":"invalid request body"}`},
		{name: "unexpected error", body: `{"name":"core","repoUrl":"/r"}`, ucErr: errPrivate, wantStatus: http.StatusInternalServerError, wantBody: wantInternalBody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := executeFunc[usecase.NewProject, usecase.ProjectView](func(context.Context, usecase.NewProject) (usecase.ProjectView, error) {
				return view, tt.ucErr
			})
			tt.method, tt.target = http.MethodPost, "/projects"
			checkCase(t, NewCreateProject(uc), tt)
		})
	}
}

func TestCreateProjectDefaultsBranch(t *testing.T) {
	var got usecase.NewProject
	uc := executeFunc[usecase.NewProject, usecase.ProjectView](func(_ context.Context, in usecase.NewProject) (usecase.ProjectView, error) {
		got = in
		return usecase.ProjectView{ID: uuid.New(), Name: in.Name, RepoURL: in.RepoURL, Branch: "main"}, nil
	})
	rec := serveCase(t, NewCreateProject(uc), publicCase{method: http.MethodPost, target: "/projects", body: `{"name":"core","repoUrl":"/repos/core"}`})
	if diff := cmp.Diff(usecase.NewProject{Name: "core", RepoURL: "/repos/core"}, got); diff != "" {
		t.Errorf("Execute() input mismatch (-want +got):\n%s", diff)
	}
	if !strings.Contains(rec.Body.String(), `"branch":"main"`) {
		t.Errorf("body = %s, want branch main", rec.Body.String())
	}
}

func TestSetDependenciesServeHTTP(t *testing.T) {
	id, dep := uuid.New(), uuid.New()
	view := usecase.ProjectView{ID: id, Name: "api", RepoURL: "/repos/api", Branch: "main", DependsOn: []uuid.UUID{dep}, Weather: stats.WeatherNone}
	wantBody := `{"id":"` + id.String() + `","name":"api","repoUrl":"/repos/api","branch":"main","productId":null,"dependsOn":["` + dep.String() + `"],"weather":"none","successRate":0,"successCount":0,"failedCount":0,"meanDurationMs":0,"lastPollError":""}`
	body := `{"dependsOn":["` + dep.String() + `"]}`
	tests := []publicCase{
		{name: "success", pathID: id.String(), body: body, wantStatus: http.StatusOK, wantBody: wantBody},
		{name: "cycle", pathID: id.String(), body: body, ucErr: cycleErr, wantStatus: http.StatusConflict, wantBody: `{"error":"dependency cycle: a -> b -> a"}`},
		{name: "unknown dependency", pathID: id.String(), body: body, ucErr: project.ErrUnknownDependency, wantStatus: http.StatusBadRequest, wantBody: `{"error":"unknown dependency"}`},
		{name: "not found", pathID: id.String(), body: body, ucErr: project.ErrNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"project not found"}`},
		{name: "invalid id", pathID: "nope", body: body, wantStatus: http.StatusBadRequest, wantBody: `{"error":"invalid project id"}`},
		{name: "invalid dependency id", pathID: id.String(), body: `{"dependsOn":["nope"]}`, wantStatus: http.StatusBadRequest, wantBody: `{"error":"dependsOn: invalid project id"}`},
		{name: "malformed body", pathID: id.String(), body: `{`, wantStatus: http.StatusBadRequest, wantBody: `{"error":"invalid request body"}`},
		{name: "unexpected error", pathID: id.String(), body: body, ucErr: errPrivate, wantStatus: http.StatusInternalServerError, wantBody: wantInternalBody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := executeFunc[usecase.DependencyChange, usecase.ProjectView](func(_ context.Context, in usecase.DependencyChange) (usecase.ProjectView, error) {
				if diff := cmp.Diff(usecase.DependencyChange{ProjectID: id, DependsOn: []uuid.UUID{dep}}, in); diff != "" {
					t.Errorf("Execute() input mismatch (-want +got):\n%s", diff)
				}
				return view, tt.ucErr
			})
			tt.method, tt.target = http.MethodPut, "/projects/"+tt.pathID+"/dependencies"
			checkCase(t, NewSetDependencies(uc), tt)
		})
	}
}

type projectDeleterFunc func(context.Context, uuid.UUID) error

func (f projectDeleterFunc) Execute(ctx context.Context, id uuid.UUID) error { return f(ctx, id) }

func TestDeleteProjectServeHTTP(t *testing.T) {
	id := uuid.New()
	tests := []publicCase{
		{name: "success", pathID: id.String(), wantStatus: http.StatusNoContent},
		{name: "has dependents", pathID: id.String(), ucErr: project.ErrHasDependents, wantStatus: http.StatusConflict, wantBody: `{"error":"project has dependents"}`},
		{name: "build active", pathID: id.String(), ucErr: project.ErrBuildActive, wantStatus: http.StatusConflict, wantBody: `{"error":"project has an active build"}`},
		{name: "not found", pathID: id.String(), ucErr: project.ErrNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"project not found"}`},
		{name: "invalid id", pathID: "nope", wantStatus: http.StatusBadRequest, wantBody: `{"error":"invalid project id"}`},
		{name: "unexpected error", pathID: id.String(), ucErr: errPrivate, wantStatus: http.StatusInternalServerError, wantBody: wantInternalBody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := projectDeleterFunc(func(_ context.Context, got uuid.UUID) error {
				if got != id {
					t.Errorf("Execute() id = %v, want %v", got, id)
				}
				return tt.ucErr
			})
			tt.method, tt.target = http.MethodDelete, "/projects/"+tt.pathID
			checkCase(t, NewDeleteProject(uc), tt)
		})
	}
}

func TestFetchGraphServeHTTP(t *testing.T) {
	a, b, product := uuid.New(), uuid.New(), uuid.New()
	view := usecase.GraphView{
		Nodes: []usecase.ProjectView{
			{ID: a, Name: "core", Status: build.StatusSuccess, Weather: stats.WeatherSunny, SuccessRate: 1, ProductID: &product},
			{ID: b, Name: "api", Weather: stats.WeatherNone, LastPollError: "boom"},
		},
		Edges: []usecase.Edge{{From: a, To: b}},
	}
	wantBody := `{"nodes":[` +
		`{"id":"` + a.String() + `","name":"core","repoUrl":"","branch":"","productId":"` + product.String() + `","dependsOn":[],"status":"success","weather":"sunny","successRate":1,"successCount":0,"failedCount":0,"meanDurationMs":0,"lastPollError":""},` +
		`{"id":"` + b.String() + `","name":"api","repoUrl":"","branch":"","productId":null,"dependsOn":[],"weather":"none","successRate":0,"successCount":0,"failedCount":0,"meanDurationMs":0,"lastPollError":"boom"}],` +
		`"edges":[{"from":"` + a.String() + `","to":"` + b.String() + `"}]}`
	tests := []struct {
		name        string
		target      string
		ucErr       error
		wantProduct *uuid.UUID
		want        publicCase
	}{
		{name: "all", target: "/graph", want: publicCase{wantStatus: http.StatusOK, wantBody: wantBody}},
		{name: "product filter", target: "/graph?product=" + product.String(), wantProduct: &product, want: publicCase{wantStatus: http.StatusOK, wantBody: wantBody}},
		{name: "invalid product", target: "/graph?product=nope", want: publicCase{wantStatus: http.StatusBadRequest, wantBody: `{"error":"invalid product id"}`}},
		{name: "unexpected error", target: "/graph", ucErr: errPrivate, want: publicCase{wantStatus: http.StatusInternalServerError, wantBody: wantInternalBody}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := executeFunc[*uuid.UUID, usecase.GraphView](func(_ context.Context, got *uuid.UUID) (usecase.GraphView, error) {
				if diff := cmp.Diff(tt.wantProduct, got); diff != "" {
					t.Errorf("Execute() product mismatch (-want +got):\n%s", diff)
				}
				return view, tt.ucErr
			})
			tt.want.method, tt.want.target = http.MethodGet, tt.target
			checkCase(t, NewFetchGraph(uc), tt.want)
		})
	}
}

type projectFetcherFunc func(context.Context, uuid.UUID) (usecase.ProjectView, []usecase.BuildView, error)

func (f projectFetcherFunc) Execute(ctx context.Context, id uuid.UUID) (usecase.ProjectView, []usecase.BuildView, error) {
	return f(ctx, id)
}

func sampleBuildView(id, runID, projectID uuid.UUID) usecase.BuildView {
	finished := fixedTime.Add(time.Minute)
	return usecase.BuildView{
		ID: id, RunID: runID, ProjectID: projectID, ProjectName: "core", Commit: "abc", Reason: "manual", Cause: "poll",
		Status: build.StatusSuccess, QueuedAt: fixedTime, StartedAt: &fixedTime, FinishedAt: &finished,
		Steps: []build.Step{{Name: "test", Status: "success", StartedAt: fixedTime, Duration: 1500 * time.Millisecond}},
	}
}

func sampleBuildBody(id, runID, projectID uuid.UUID) string {
	return `{"id":"` + id.String() + `","runId":"` + runID.String() + `","projectId":"` + projectID.String() +
		`","projectName":"core","commit":"abc","reason":"manual","cause":"poll","status":"success","queuedAt":"` + fixedTimeFormatted +
		`","startedAt":"` + fixedTimeFormatted + `","finishedAt":"2026-11-30T12:01:00Z",` +
		`"steps":[{"name":"test","status":"success","startedAt":"` + fixedTimeFormatted + `","durationMs":1500}]}`
}

func TestFetchProjectServeHTTP(t *testing.T) {
	id, buildID, runID := uuid.New(), uuid.New(), uuid.New()
	view := usecase.ProjectView{ID: id, Name: "core", RepoURL: "/repos/core", Branch: "main", Status: build.StatusSuccess, Weather: stats.WeatherSunny, SuccessRate: 0.75, Success: 3, Failed: 1, MeanDuration: 2500 * time.Millisecond}
	wantBody := `{"id":"` + id.String() + `","name":"core","repoUrl":"/repos/core","branch":"main","productId":null,"dependsOn":[],"status":"success","weather":"sunny","successRate":0.75,"successCount":3,"failedCount":1,"meanDurationMs":2500,"lastPollError":"",` +
		`"builds":[` + sampleBuildBody(buildID, runID, id) + `]}`
	tests := []publicCase{
		{name: "success", pathID: id.String(), wantStatus: http.StatusOK, wantBody: wantBody},
		{name: "not found", pathID: id.String(), ucErr: project.ErrNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"project not found"}`},
		{name: "invalid id", pathID: "nope", wantStatus: http.StatusBadRequest, wantBody: `{"error":"invalid project id"}`},
		{name: "unexpected error", pathID: id.String(), ucErr: errPrivate, wantStatus: http.StatusInternalServerError, wantBody: wantInternalBody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := projectFetcherFunc(func(context.Context, uuid.UUID) (usecase.ProjectView, []usecase.BuildView, error) {
				return view, []usecase.BuildView{sampleBuildView(buildID, runID, id)}, tt.ucErr
			})
			tt.method, tt.target = http.MethodGet, "/projects/"+tt.pathID
			checkCase(t, NewFetchProject(uc), tt)
		})
	}
}

type statsFetcherFunc func(context.Context) (usecase.StatsView, error)

func (f statsFetcherFunc) Execute(ctx context.Context) (usecase.StatsView, error) { return f(ctx) }

func TestFetchStatsServeHTTP(t *testing.T) {
	id, shop, idle := uuid.New(), uuid.New(), uuid.New()
	view := usecase.StatsView{
		Success: 3, Failed: 1, Rate: 0.75, MeanDuration: 2500 * time.Millisecond,
		Products: []usecase.ProductView{
			{ID: shop, Name: "shop", Status: build.StatusRunning, SuccessRate: 0.75, Success: 3, Failed: 1, MeanDuration: 2500 * time.Millisecond},
			{ID: idle, Name: "idle"},
		},
		Projects: []usecase.ProjectView{{ID: id, Name: "core", Weather: stats.WeatherRain, SuccessRate: 0.5}},
	}
	wantBody := `{"success":3,"failed":1,"rate":0.75,"meanDurationMs":2500,"products":[` +
		`{"id":"` + shop.String() + `","name":"shop","status":"running","success":3,"failed":1,"rate":0.75,"meanDurationMs":2500},` +
		`{"id":"` + idle.String() + `","name":"idle","success":0,"failed":0,"rate":0,"meanDurationMs":0}],` +
		`"projects":[{"id":"` + id.String() + `","name":"core","weather":"rain","successRate":0.5}]}`
	tests := []publicCase{
		{name: "success", wantStatus: http.StatusOK, wantBody: wantBody},
		{name: "unexpected error", ucErr: errPrivate, wantStatus: http.StatusInternalServerError, wantBody: wantInternalBody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := statsFetcherFunc(func(context.Context) (usecase.StatsView, error) { return view, tt.ucErr })
			tt.method, tt.target = http.MethodGet, "/stats"
			checkCase(t, NewFetchStats(uc), tt)
		})
	}
}

func TestFetchBuildServeHTTP(t *testing.T) {
	id, runID, projectID := uuid.New(), uuid.New(), uuid.New()
	tests := []publicCase{
		{name: "success", pathID: id.String(), wantStatus: http.StatusOK, wantBody: sampleBuildBody(id, runID, projectID)},
		{name: "not found", pathID: id.String(), ucErr: build.ErrNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"build not found"}`},
		{name: "invalid id", pathID: "nope", wantStatus: http.StatusBadRequest, wantBody: `{"error":"invalid build id"}`},
		{name: "unexpected error", pathID: id.String(), ucErr: errPrivate, wantStatus: http.StatusInternalServerError, wantBody: wantInternalBody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := executeFunc[uuid.UUID, usecase.BuildView](func(context.Context, uuid.UUID) (usecase.BuildView, error) {
				return sampleBuildView(id, runID, projectID), tt.ucErr
			})
			tt.method, tt.target = http.MethodGet, "/builds/"+tt.pathID
			checkCase(t, NewFetchBuild(uc), tt)
		})
	}
}

func TestFetchBuildOmitsUnsetTimes(t *testing.T) {
	uc := executeFunc[uuid.UUID, usecase.BuildView](func(context.Context, uuid.UUID) (usecase.BuildView, error) {
		return usecase.BuildView{Status: build.StatusQueued, QueuedAt: fixedTime}, nil
	})
	rec := serveCase(t, NewFetchBuild(uc), publicCase{method: http.MethodGet, target: "/builds/x", pathID: uuid.New().String()})
	body := rec.Body.String()
	if strings.Contains(body, "startedAt") || strings.Contains(body, "finishedAt") || !strings.Contains(body, `"steps":[]`) {
		t.Errorf("body = %s, want no startedAt/finishedAt and empty steps", body)
	}
}

func TestReadLogServeHTTP(t *testing.T) {
	id := uuid.New()
	chunks := []build.LogChunk{{Seq: 4, Text: "a"}, {Seq: 5, Text: "b"}}
	logsPath := "/builds/" + id.String() + "/logs"
	tests := []struct {
		name      string
		target    string
		ucErr     error
		wantAfter int
		want      publicCase
	}{
		{name: "after", target: logsPath + "?after=3", wantAfter: 3, want: publicCase{wantStatus: http.StatusOK, wantBody: `[{"seq":4,"text":"a"},{"seq":5,"text":"b"}]`}},
		{name: "default after", target: logsPath, want: publicCase{wantStatus: http.StatusOK, wantBody: `[{"seq":4,"text":"a"},{"seq":5,"text":"b"}]`}},
		{name: "invalid after", target: logsPath + "?after=x", want: publicCase{wantStatus: http.StatusBadRequest, wantBody: `{"error":"invalid after"}`}},
		{name: "not found", target: logsPath, ucErr: build.ErrNotFound, want: publicCase{wantStatus: http.StatusNotFound, wantBody: `{"error":"build not found"}`}},
		{name: "unexpected error", target: logsPath, ucErr: errPrivate, want: publicCase{wantStatus: http.StatusInternalServerError, wantBody: wantInternalBody}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := executeFunc[usecase.LogQuery, []build.LogChunk](func(_ context.Context, q usecase.LogQuery) ([]build.LogChunk, error) {
				if diff := cmp.Diff(usecase.LogQuery{BuildID: id, AfterSeq: tt.wantAfter}, q); diff != "" {
					t.Errorf("Execute() query mismatch (-want +got):\n%s", diff)
				}
				return chunks, tt.ucErr
			})
			tt.want.method, tt.want.target, tt.want.pathID = http.MethodGet, tt.target, id.String()
			checkCase(t, NewReadLog(uc), tt.want)
		})
	}
}

func TestReadLogInvalidID(t *testing.T) {
	uc := executeFunc[usecase.LogQuery, []build.LogChunk](func(context.Context, usecase.LogQuery) ([]build.LogChunk, error) {
		t.Error("Execute() called, want no call")
		return nil, nil
	})
	checkCase(t, NewReadLog(uc), publicCase{method: http.MethodGet, target: "/builds/nope/logs", pathID: "nope", wantStatus: http.StatusBadRequest, wantBody: `{"error":"invalid build id"}`})
}

type runTriggerFunc func(context.Context, uuid.UUID, string) (uuid.UUID, error)

func (f runTriggerFunc) Trigger(ctx context.Context, id uuid.UUID, cause string) (uuid.UUID, error) {
	return f(ctx, id, cause)
}

func TestTriggerRunServeHTTP(t *testing.T) {
	id, runID := uuid.New(), uuid.New()
	tests := []publicCase{
		{name: "success", pathID: id.String(), wantStatus: http.StatusAccepted, wantBody: `{"runId":"` + runID.String() + `"}`},
		{name: "not found", pathID: id.String(), ucErr: project.ErrNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"project not found"}`},
		{name: "already active", pathID: id.String(), ucErr: usecase.ErrAlreadyActive, wantStatus: http.StatusConflict, wantBody: `{"error":"project already has an active build"}`},
		{name: "invalid id", pathID: "nope", wantStatus: http.StatusBadRequest, wantBody: `{"error":"invalid project id"}`},
		{name: "unexpected error", pathID: id.String(), ucErr: errPrivate, wantStatus: http.StatusInternalServerError, wantBody: wantInternalBody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := runTriggerFunc(func(_ context.Context, got uuid.UUID, cause string) (uuid.UUID, error) {
				if got != id || cause != "manual" {
					t.Errorf("Trigger() = (%v, %q), want (%v, manual)", got, cause, id)
				}
				return runID, tt.ucErr
			})
			tt.method, tt.target = http.MethodPost, "/projects/"+tt.pathID+"/runs"
			checkCase(t, NewTriggerRun(uc), tt)
		})
	}
}

func TestPublicRouteTimeouts(t *testing.T) {
	tests := []struct {
		pattern string
		c       Controller
		want    time.Duration
	}{
		{"GET /products", NewListProducts(nil), 10 * time.Second},
		{"POST /products", NewCreateProduct(nil), 10 * time.Second},
		{"GET /graph", NewFetchGraph(nil), 10 * time.Second},
		{"POST /projects", NewCreateProject(nil), 10 * time.Second},
		{"GET /projects/{id}", NewFetchProject(nil), 10 * time.Second},
		{"DELETE /projects/{id}", NewDeleteProject(nil), 10 * time.Second},
		{"PUT /projects/{id}/dependencies", NewSetDependencies(nil), 10 * time.Second},
		{"POST /projects/{id}/runs", NewTriggerRun(nil), 65 * time.Second},
		{"GET /stats", NewFetchStats(nil), 10 * time.Second},
		{"GET /builds/{id}", NewFetchBuild(nil), 10 * time.Second},
		{"GET /builds/{id}/logs", NewReadLog(nil), 10 * time.Second},
		{"GET /events", NewBuildEvents(nil, nil), 0},
		{"GET /builds/{id}/logs/stream", NewLogStream(nil, nil), 0},
		{"POST /internal/v1/runs", NewCreateRun(nil), 60 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			r := tt.c.Route()
			if r.Pattern != tt.pattern || r.Timeout != tt.want {
				t.Errorf("Route() = (%q, %v), want (%q, %v)", r.Pattern, r.Timeout, tt.pattern, tt.want)
			}
		})
	}
}
