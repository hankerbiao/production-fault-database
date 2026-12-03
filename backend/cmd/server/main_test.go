package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"production-fault-gateway/internal/store"
)

type fakeStore struct {
	pingErr              error
	list                 store.ListResult
	orders               store.OrderListResult
	stats                store.StatsResult
	ostats               store.OrderStatsResult
	models               store.OrderModelsResult
	customerIDs          store.OrderCustomerIDsResult
	orderOptions         store.OrderOptionsResult
	err                  error
	gotPage, gotPageSize int
	gotIncludeTotal      bool
	gotFilters           store.Filters
	gotOrderFilters      store.OrderFilters
	gotID                string
	kkDetail             bson.M
	gotAll               bool
	gotPreview           bool
	gotViewID            string
	gotViewFilters       store.ViewFilters
	exportResource       string
	exportKeys           []string
	exportItems          []bson.M
	viewItems            map[string][]bson.M
	kkDeliveries         store.KKDeliveryListResult
	gotKKFilters         store.KKDeliveryFilters
	gotKKDeliverySNs     []string
}

func (f *fakeStore) ExportRows(_ context.Context, resource string, keys []string) ([]bson.M, error) {
	f.exportResource, f.exportKeys = resource, keys
	return f.exportItems, f.err
}

func (f *fakeStore) ExportVersion(context.Context) (map[string]string, error) {
	return map[string]string{"orders": "v1", "faults": "v2", "bindings": "v3"}, f.err
}

func TestExportRows(t *testing.T) {
	f := &fakeStore{exportItems: []bson.M{{"_id": "SG:1", "data": bson.M{"POSNR": "000010", "IF_L6": ""}}}}
	router := registerRoutes(newTestServer(f))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("POST", "/api/exports/rows", strings.NewReader(`{"resource":"orders","keys":["SG:1"]}`)))
	var result struct {
		Items    []bson.M `json:"items"`
		Complete bool     `json:"complete"`
		Total    int      `json:"total"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if response.Code != 200 || !result.Complete || result.Total != 1 || f.exportResource != "orders" || len(f.exportKeys) != 1 || len(result.Items) != 1 {
		t.Fatalf("status=%d body=%s resource=%s keys=%v", response.Code, response.Body.String(), f.exportResource, f.exportKeys)
	}
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("POST", "/api/exports/rows", strings.NewReader(`{"resource":"bom","keys":["1"]}`)))
	if response.Code != 200 || f.exportResource != "bom" {
		t.Fatalf("BOM export status=%d body=%s resource=%s", response.Code, response.Body.String(), f.exportResource)
	}
	for _, body := range []string{`{`, `{"resource":"other","keys":["1"]}`, `{"resource":"faults","keys":[""]}`, `{"resource":"faults","keys":[1]}`} {
		response = httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest("POST", "/api/exports/rows", strings.NewReader(body)))
		if response.Code != 400 {
			t.Fatalf("body=%s status=%d", body, response.Code)
		}
	}
	body, _ := json.Marshal(map[string]any{"resource": "faults", "keys": make([]string, 1001)})
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("POST", "/api/exports/rows", strings.NewReader(string(body))))
	if response.Code != 400 {
		t.Fatalf("oversized request status=%d", response.Code)
	}
	f.err = store.ErrExportBatchTooLarge
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("POST", "/api/exports/rows", strings.NewReader(`{"resource":"faults","keys":["1"]}`)))
	if response.Code != 413 || strings.Contains(response.Body.String(), `"items"`) {
		t.Fatalf("truncated rows leaked: status=%d body=%s", response.Code, response.Body.String())
	}
	f.err = store.ErrBOMExportBatchTooLarge
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("POST", "/api/exports/rows", strings.NewReader(`{"resource":"bom","keys":["1"]}`)))
	if response.Code != 413 || strings.Contains(response.Body.String(), `"items"`) {
		t.Fatalf("oversized BOM export status=%d body=%s", response.Code, response.Body.String())
	}
	f.err = nil
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("GET", "/api/exports/version", nil))
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"bindings":"v3"`) {
		t.Fatalf("version status=%d body=%s", response.Code, response.Body.String())
	}
}

func (f *fakeStore) Ping(context.Context) error { return f.pingErr }
func (f *fakeStore) List(_ context.Context, filters store.Filters, page, pageSize int, includeTotal bool) (store.ListResult, error) {
	f.gotFilters, f.gotPage, f.gotPageSize, f.gotIncludeTotal = filters, page, pageSize, includeTotal
	if f.err != nil {
		return store.ListResult{}, f.err
	}
	return f.list, nil
}
func (f *fakeStore) FaultDetail(_ context.Context, id string) (store.FaultDetail, error) {
	f.gotID = id
	if f.err != nil {
		return store.FaultDetail{}, f.err
	}
	return store.FaultDetail{}, nil
}
func (f *fakeStore) Stats(_ context.Context, filters store.Filters) (store.StatsResult, error) {
	f.gotFilters = filters
	if f.err != nil {
		return store.StatsResult{}, f.err
	}
	return f.stats, nil
}
func (f *fakeStore) Orders(_ context.Context, filters store.OrderFilters, page, pageSize int, includeTotal bool) (store.OrderListResult, error) {
	f.gotOrderFilters, f.gotPage, f.gotPageSize, f.gotIncludeTotal = filters, page, pageSize, includeTotal
	if f.err != nil {
		return store.OrderListResult{}, f.err
	}
	return f.orders, nil
}
func (f *fakeStore) OrdersAll(_ context.Context, filters store.OrderFilters) (store.OrderListResult, error) {
	f.gotOrderFilters, f.gotAll = filters, true
	if f.err != nil {
		return store.OrderListResult{}, f.err
	}
	return f.orders, nil
}
func (f *fakeStore) OrderDetail(_ context.Context, id string) (store.OrderDetail, error) {
	f.gotID = id
	if f.err != nil {
		return store.OrderDetail{}, f.err
	}
	return store.OrderDetail{}, nil
}
func (f *fakeStore) OrderStats(_ context.Context, filters store.OrderFilters) (store.OrderStatsResult, error) {
	f.gotOrderFilters = filters
	if f.err != nil {
		return store.OrderStatsResult{}, f.err
	}
	return f.ostats, nil
}
func (f *fakeStore) OrderModels(_ context.Context, _ string) (store.OrderModelsResult, error) {
	if f.err != nil {
		return store.OrderModelsResult{}, f.err
	}
	return f.models, nil
}
func (f *fakeStore) OrderCustomerIDs(context.Context) (store.OrderCustomerIDsResult, error) {
	if f.err != nil {
		return store.OrderCustomerIDsResult{}, f.err
	}
	return f.customerIDs, nil
}
func (f *fakeStore) OrderOptions(context.Context, string) (store.OrderOptionsResult, error) {
	if f.err != nil {
		return store.OrderOptionsResult{}, f.err
	}
	return f.orderOptions, nil
}
func (f *fakeStore) ViewOptions(context.Context, string, string) (store.ViewOptionsResult, error) {
	return store.ViewOptionsResult{Items: []string{"5000公司"}}, f.err
}
func (f *fakeStore) DataStatus(context.Context) (store.DataStatus, error) {
	return store.DataStatus{}, f.err
}
func (f *fakeStore) SyncRun(context.Context, string) (store.SyncRun, error) {
	return nil, mongo.ErrNoDocuments
}
func (f *fakeStore) LatestSyncRun(context.Context) (store.SyncRun, error) {
	return nil, mongo.ErrNoDocuments
}
func (f *fakeStore) LatestTaskSyncRun(context.Context, string, bool) (store.SyncRun, error) {
	return nil, mongo.ErrNoDocuments
}
func (f *fakeStore) SyncRuns(context.Context, int) ([]store.SyncRun, error) { return nil, f.err }
func (f *fakeStore) FaultSNs(context.Context, store.Filters) ([]store.FaultSN, error) {
	return nil, f.err
}
func (f *fakeStore) FaultRowsBySNS(context.Context, []string, string, string, string, string) ([]bson.M, error) {
	return nil, f.err
}
func (f *fakeStore) ViewList(_ context.Context, viewID string, filters store.ViewFilters, page, pageSize int, preview, includeTotal bool) (store.ViewListResult, error) {
	f.gotViewID, f.gotViewFilters, f.gotPage, f.gotPageSize, f.gotPreview, f.gotIncludeTotal = viewID, filters, page, pageSize, preview, includeTotal
	if f.err != nil {
		return store.ViewListResult{}, f.err
	}
	all, ok := f.viewItems[viewID]
	if !ok {
		return store.ViewListResult{}, nil
	}
	start := (page - 1) * pageSize
	if start > len(all) {
		start = len(all)
	}
	end := start + pageSize
	if end > len(all) {
		end = len(all)
	}
	items := all[start:end]
	if preview {
		items = all[start:]
		if len(items) > pageSize {
			items = items[:pageSize]
		}
	}
	return store.ViewListResult{Items: items, Page: page, PageSize: pageSize, Total: int64(len(all))}, nil
}
func (f *fakeStore) ViewListAll(context.Context, string, store.ViewFilters) (store.ViewListResult, error) {
	return store.ViewListResult{}, f.err
}
func (f *fakeStore) KKDeliveryRecords(_ context.Context, filters store.KKDeliveryFilters, page, pageSize int) (store.KKDeliveryListResult, error) {
	f.gotKKFilters, f.gotPage, f.gotPageSize = filters, page, pageSize
	if f.err != nil {
		return store.KKDeliveryListResult{}, f.err
	}
	return f.kkDeliveries, nil
}
func (f *fakeStore) KKDeliverySNs(_ context.Context, sns []string) ([]string, error) {
	f.gotKKDeliverySNs = sns
	if f.err != nil {
		return nil, f.err
	}
	return append([]string(nil), sns...), nil
}
func (f *fakeStore) KKDeliveryStream(_ context.Context, filters store.KKDeliveryFilters, out io.Writer) error {
	f.gotKKFilters = filters
	if f.err == nil {
		_, _ = io.WriteString(out, "销售订单号,物料号,交付日期,客户号,工厂,设备序列号（SERNR）,SN\r\n")
	}
	return f.err
}
func (f *fakeStore) KKDeliveryDetail(_ context.Context, id string) (bson.M, error) {
	f.gotID = id
	return f.kkDetail, f.err
}
func (f *fakeStore) KKShipmentBatches(_ context.Context, from, to string) ([]store.KKShipmentBatch, error) {
	f.gotKKFilters.DateFrom, f.gotKKFilters.DateTo = from, to
	return []store.KKShipmentBatch{{SalesOrder: "XNC1", ShipmentDate: to, Quantity: 3}}, f.err
}
func (f *fakeStore) KKCumulativeDeliveries(_ context.Context, dateTo string) (store.KKCumulativeResult, error) {
	f.gotKKFilters.DateTo = dateTo
	return store.KKCumulativeResult{DateTo: dateTo, Quantity: 3, BatchCount: 1, Items: []store.KKCumulativeDelivery{{SalesOrder: "SO1", Month: "2026-11", Quantity: 3, Devices: 2}}}, f.err
}
func (f *fakeStore) KKDeliveryShipmentStats(_ context.Context, filters store.KKDeliveryFilters) (store.KKShipmentStats, error) {
	f.gotKKFilters = filters
	return store.KKShipmentStats{DeviceCount: 2, ByModel: []store.KKShipmentModel{{Model: "6215 C2", Devices: 2}}}, f.err
}
func (f *fakeStore) ViewBOMStream(context.Context, store.ViewFilters, io.Writer) error { return f.err }

func (f *fakeStore) ViewSCSStream(_ context.Context, viewID string, filters store.ViewFilters, out io.Writer) error {
	f.gotViewID, f.gotViewFilters = viewID, filters
	if f.err == nil {
		_, _ = io.WriteString(out, "id\n")
	}
	return f.err
}
func (f *fakeStore) ViewDetail(context.Context, string, string) (store.ViewDetailResult, error) {
	return store.ViewDetailResult{}, f.err
}
func (f *fakeStore) ViewStats(context.Context, string, store.ViewFilters) (store.ViewStatsResult, error) {
	return store.ViewStatsResult{}, f.err
}
func newTestServer(f *fakeStore) *server { return &server{store: f, sync: newSyncManager()} }

func TestAPIDocumentEndpoints(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "openapi.json"), []byte(`{"openapi":"3.0.3"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agent-guide.md"), []byte("# Agent"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("API_DOCS_DIR", dir)
	s := newTestServer(&fakeStore{})
	for _, tc := range []struct{ path, contentType, body string }{{"/api/openapi.json", "application/json; charset=utf-8", `{"openapi":"3.0.3"}`}, {"/api/agent-guide.md", "text/markdown; charset=utf-8", "# Agent"}} {
		r := httptest.NewRecorder()
		s.apiDocument(r, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if r.Code != http.StatusOK || r.Header().Get("Content-Type") != tc.contentType || strings.TrimSpace(r.Body.String()) != tc.body {
			t.Fatalf("%s: status=%d type=%q body=%q", tc.path, r.Code, r.Header().Get("Content-Type"), r.Body.String())
		}
	}
	r := httptest.NewRecorder()
	s.apiDocument(r, httptest.NewRequest(http.MethodGet, "/api/secret.txt", nil))
	if r.Code != http.StatusNotFound {
		t.Fatalf("unsupported status=%d", r.Code)
	}
	t.Setenv("API_DOCS_DIR", filepath.Join(dir, "missing"))
	r = httptest.NewRecorder()
	s.apiDocument(r, httptest.NewRequest(http.MethodGet, "/api/openapi.json", nil))
	if r.Code != http.StatusNotFound {
		t.Fatalf("missing status=%d", r.Code)
	}
}

func TestOpenAPICoversRegisteredAPIRoutes(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "docs", "openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	expected := map[string][]string{
		"/api/exports/rows": {"post"}, "/api/exports/version": {"get"},
		"/api/health": {"get"}, "/api/config": {"get"}, "/api/faults": {"get"}, "/api/faults/lookup": {"post"}, "/api/faults/by-sns": {"get", "post"},
		"/api/faults/by-orders": {"get"}, "/api/faults/detail": {"get"}, "/api/faults/stats": {"get"}, "/api/orders": {"get"},
		"/api/orders/all": {"get"}, "/api/orders/detail": {"get"}, "/api/orders/stats": {"get"}, "/api/orders/models": {"get"}, "/api/orders/customer-ids": {"get"}, "/api/orders/options": {"get"},
		"/api/views/{viewID}": {"get"}, "/api/views/{viewID}/all": {"get"}, "/api/views/{viewID}/stream": {"get"}, "/api/views/{viewID}/detail": {"get"}, "/api/views/{viewID}/stats": {"get"},
		"/api/sync/incremental": {"post"}, "/api/sync/status": {"get"}, "/api/sync/tasks": {"get"}, "/api/sync/runs": {"get", "post"}, "/api/sync/runs/{id}": {"get"}, "/api/sync/runs/{id}/retry": {"post"}, "/api/data-status": {"get"},
	}
	for path, methods := range expected {
		for _, method := range methods {
			if _, ok := spec.Paths[path][method]; !ok {
				t.Errorf("missing OpenAPI operation %s %s", method, path)
			}
		}
	}
}

func TestHealthAndJSONErrors(t *testing.T) {
	t.Run("healthy", func(t *testing.T) {
		f := &fakeStore{}
		r := httptest.NewRecorder()
		newTestServer(f).health(r, httptest.NewRequest(http.MethodGet, "/api/health", nil))
		if r.Code != http.StatusOK || r.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatalf("status=%d content-type=%q", r.Code, r.Header().Get("Content-Type"))
		}
	})
	t.Run("unhealthy", func(t *testing.T) {
		f := &fakeStore{pingErr: errors.New("mongo down")}
		r := httptest.NewRecorder()
		newTestServer(f).health(r, httptest.NewRequest(http.MethodGet, "/api/health", nil))
		var body map[string]any
		if r.Code != http.StatusServiceUnavailable || json.NewDecoder(r.Body).Decode(&body) != nil || body["status"] != "unhealthy" {
			t.Fatalf("code=%d body=%v", r.Code, body)
		}
	})
}

func TestServiceConfigRedactsCredentials(t *testing.T) {
	t.Setenv("MONGODB_URI", "mongodb://report_user:secret-password@mongo.example:27017/?authSource=admin&tls=true")
	t.Setenv("MONGODB_DATABASE", "faults")
	t.Setenv("MONGODB_COLLECTION", "repairs")
	config := newServiceConfig()
	body, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "secret-password") || strings.Contains(string(body), "report_user") {
		t.Fatalf("credentials leaked in config: %s", body)
	}
	if config.Database.Address != "mongo.example:27017" || !config.Database.AuthenticationSet || !config.Database.TLS {
		t.Fatalf("database config=%+v", config.Database)
	}
}

func TestServiceConfigEndpointReportsDatabaseStatus(t *testing.T) {
	s := newTestServer(&fakeStore{})
	s.config = newServiceConfig()
	r := httptest.NewRecorder()
	s.serviceConfig(r, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	if r.Code != http.StatusOK {
		t.Fatalf("status=%d", r.Code)
	}
	var result serviceConfig
	if err := json.NewDecoder(r.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Database.Status != "已连接" || result.Database.Address == "" {
		t.Fatalf("config=%+v", result)
	}
}

func TestFaultsNormalisePaginationAndFilters(t *testing.T) {
	f := &fakeStore{list: store.ListResult{Page: 1, PageSize: 20}}
	r := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/faults?page=0&pageSize=999&keyword=%20abc%20&hostBarcode=%20PC-1%20", nil)
	newTestServer(f).faults(r, req)
	if r.Code != http.StatusOK || f.gotPage != 1 || f.gotPageSize != 20 {
		t.Fatalf("status=%d page=%d size=%d", r.Code, f.gotPage, f.gotPageSize)
	}
	if f.gotFilters.Keyword != "abc" || f.gotFilters.HostBarcode != "PC-1" {
		t.Fatalf("filters=%+v", f.gotFilters)
	}
}

func TestDetailEndpoints(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		handler    func(*server, http.ResponseWriter, *http.Request)
	}{
		{"fault", "/api/faults/detail", (*server).faultDetail},
		{"order", "/api/orders/detail", (*server).orderDetail},
	} {
		t.Run(tc.name+" missing id", func(t *testing.T) {
			r := httptest.NewRecorder()
			tc.handler(newTestServer(&fakeStore{}), r, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if r.Code != http.StatusBadRequest {
				t.Fatalf("status=%d", r.Code)
			}
		})
		t.Run(tc.name+" not found", func(t *testing.T) {
			f := &fakeStore{err: mongo.ErrNoDocuments}
			r := httptest.NewRecorder()
			tc.handler(newTestServer(f), r, httptest.NewRequest(http.MethodGet, tc.path+"?id=x", nil))
			if r.Code != http.StatusNotFound || f.gotID != "x" {
				t.Fatalf("status=%d id=%q", r.Code, f.gotID)
			}
		})
	}
}

func TestOrdersAndCORS(t *testing.T) {
	f := &fakeStore{orders: store.OrderListResult{Page: 2, PageSize: 3}}
	r := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/orders?page=2&pageSize=3&source=SG&customer=%E5%AE%A2%E6%88%B7A&gstrsFrom=2026-01-01&gstrsTo=2026-01-31&keyword=%20SO-1%20", nil)
	newTestServer(f).orders(r, req)
	if r.Code != http.StatusOK || f.gotPage != 2 || f.gotPageSize != 3 {
		t.Fatalf("status=%d page=%d size=%d", r.Code, f.gotPage, f.gotPageSize)
	}
	if f.gotOrderFilters.Keyword != "SO-1" || f.gotOrderFilters.Source != "SG" || f.gotOrderFilters.Customer != "客户A" || f.gotOrderFilters.GSTRSFrom != "2026-01-01" || f.gotOrderFilters.GSTRSTo != "2026-01-31" {
		t.Fatalf("filters=%+v", f.gotOrderFilters)
	}
	if !f.gotIncludeTotal {
		t.Fatal("ordinary order pagination must include total by default")
	}

	h := cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	preflight := httptest.NewRecorder()
	h.ServeHTTP(preflight, httptest.NewRequest(http.MethodOptions, "/api", nil))
	if preflight.Code != http.StatusNoContent || preflight.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("preflight=%d headers=%v", preflight.Code, preflight.Header())
	}
}

func TestListEndpointsCanSkipTotalCount(t *testing.T) {
	for _, tc := range []struct {
		name  string
		path  string
		call  func(*server, http.ResponseWriter, *http.Request)
		check func(*fakeStore) bool
	}{
		{"faults", "/api/faults?includeTotal=false", (*server).faults, func(f *fakeStore) bool { return !f.gotIncludeTotal }},
		{"orders", "/api/orders?includeTotal=false", (*server).orders, func(f *fakeStore) bool { return !f.gotIncludeTotal }},
		{"views", "/api/views/Z_V_ZMES_T_001?includeTotal=false", (*server).viewList, func(f *fakeStore) bool { return !f.gotIncludeTotal }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeStore{}
			r := httptest.NewRecorder()
			tc.call(newTestServer(f), r, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if r.Code != http.StatusOK || !tc.check(f) {
				t.Fatalf("status=%d includeTotal=%v", r.Code, f.gotIncludeTotal)
			}
		})
	}
}

func TestOrdersAllUsesFiltersWithoutBoardPagination(t *testing.T) {
	f := &fakeStore{orders: store.OrderListResult{Items: []store.Order{{AUFNR: "PO-ALL"}}, Total: 1}}
	r := httptest.NewRecorder()
	newTestServer(f).orders(r, httptest.NewRequest(http.MethodGet, "/api/orders?all=true&productionOrder=PO-ALL&source=SG&page=9&pageSize=20", nil))
	if r.Code != http.StatusOK || !f.gotAll || f.gotOrderFilters.ProductionOrder != "PO-ALL" || f.gotOrderFilters.Source != "SG" {
		t.Fatalf("status=%d all=%v filters=%+v", r.Code, f.gotAll, f.gotOrderFilters)
	}
}

func TestOrderFiltersSupportActualShipmentQuery(t *testing.T) {
	query := url.Values{
		"shipmentDateFrom": {"2026-09-01"},
		"shipmentDateTo":   {"2026-09-30"},
		"company5000":      {"true"},
		"shipmentOnly":     {"true"},
	}
	filters := orderFilters(query)
	if filters.ShipmentDateFrom != "2026-09-01" || filters.ShipmentDateTo != "2026-09-30" || filters.Company5000 != "yes" || !filters.ShipmentOnly {
		t.Fatalf("filters=%+v", filters)
	}
}

func TestOrderOverseasFilterAcrossEndpoints(t *testing.T) {
	for _, endpoint := range []string{"/api/orders", "/api/orders/all", "/api/orders?all=true", "/api/orders/stats"} {
		for _, value := range []string{"true", " TRUE ", "1", "false", ""} {
			t.Run(endpoint+"/"+value, func(t *testing.T) {
				f := &fakeStore{}
				target, err := url.Parse(endpoint)
				if err != nil {
					t.Fatal(err)
				}
				params := target.Query()
				params.Set("overseas", value)
				params.Set("source", "SG")
				target.RawQuery = params.Encode()
				response := httptest.NewRecorder()
				registerRoutes(newTestServer(f)).ServeHTTP(response, httptest.NewRequest(http.MethodGet, target.String(), nil))
				want := value == "true" || value == " TRUE " || value == "1"
				if response.Code != http.StatusOK || f.gotOrderFilters.Overseas != want || f.gotOrderFilters.Source != "SG" {
					t.Fatalf("status=%d filters=%+v, want Overseas=%v", response.Code, f.gotOrderFilters, want)
				}
			})
		}
	}
}

func TestOrderModels(t *testing.T) {
	f := &fakeStore{models: store.OrderModelsResult{Items: []string{"M-1", "M-2"}}}
	r := httptest.NewRecorder()
	newTestServer(f).orderModels(r, httptest.NewRequest(http.MethodGet, "/api/orders/models?keyword=M", nil))
	if r.Code != http.StatusOK {
		t.Fatalf("status=%d", r.Code)
	}
	var result store.OrderModelsResult
	if err := json.NewDecoder(r.Body).Decode(&result); err != nil || len(result.Items) != 2 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}

func TestOrderCustomerIDs(t *testing.T) {
	f := &fakeStore{customerIDs: store.OrderCustomerIDsResult{Items: []string{"C-1", "C-2"}}}
	r := httptest.NewRecorder()
	newTestServer(f).orderCustomerIDs(r, httptest.NewRequest(http.MethodGet, "/api/orders/customer-ids", nil))
	if r.Code != http.StatusOK {
		t.Fatalf("status=%d", r.Code)
	}
	var result store.OrderCustomerIDsResult
	if err := json.NewDecoder(r.Body).Decode(&result); err != nil || len(result.Items) != 2 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}

func TestFilterHelpers(t *testing.T) {
	q := url.Values{"keyword": {" a "}, "source": {" SG "}, "sns": {"SN1,SN2"}, "productionOrders": {"00012,13"}, "dateFrom": {"2026-01-01"}, "station": {"ST-1"}, "timeField": {" planned "}, "company5000": {" 是 "}, "nonCriticalMaterialSerial": {" 37001343 "}, "materialCode": {" MAT-1 "}}
	if repairFilters(q).Keyword != "a" || orderFilters(q).Source != "SG" {
		t.Fatal("query values were not trimmed")
	}
	filters := repairFilters(q)
	if filters.SNS != "SN1,SN2" || filters.ProductionOrders != "00012,13" || filters.DateFrom != "2026-01-01" || filters.Station != "ST-1" || filters.TimeField != "planned" || filters.Company5000 != "yes" || filters.NonCriticalMaterialSerial != "37001343" || filters.MaterialCode != "MAT-1" {
		t.Fatalf("extended filters=%+v", filters)
	}
	parsedViewFilters := viewFilters(url.Values{"missingSalesOrder": {" true "}, "orderType": {" ZP01 "}, "cpx": {" 海光服务器产品事业部 "}})
	if !parsedViewFilters.MissingSalesOrder {
		t.Fatal("missingSalesOrder was not parsed")
	}
	if parsedViewFilters.OrderType != "ZP01" {
		t.Fatalf("orderType=%q", parsedViewFilters.OrderType)
	}
	if parsedViewFilters.CPX != "海光服务器产品事业部" {
		t.Fatalf("cpx=%q", parsedViewFilters.CPX)
	}
}

func TestViewAndDataStatusRoutes(t *testing.T) {
	f := &fakeStore{}
	r := httptest.NewRecorder()
	newTestServer(f).viewList(r, httptest.NewRequest(http.MethodGet, "/api/views/Z_V_ZMES_T_001?stationCode=LINE-1&sn=SN-1&dateFrom=2026-01-01", nil))
	if r.Code != http.StatusOK {
		t.Fatalf("view route status=%d", r.Code)
	}
	r = httptest.NewRecorder()
	newTestServer(f).dataStatus(r, httptest.NewRequest(http.MethodGet, "/api/data-status", nil))
	if r.Code != http.StatusOK {
		t.Fatalf("data status=%d", r.Code)
	}
}

func TestStationPassThroughEndpointsAreRemoved(t *testing.T) {
	router := registerRoutes(newTestServer(&fakeStore{}))
	for _, request := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/api/views/Z_V_ZMES_T_001/stream", nil),
		httptest.NewRequest(http.MethodPost, "/api/views/Z_V_ZMES_T_001/stream", strings.NewReader(`{"productionOrders":["1"]}`)),
		httptest.NewRequest(http.MethodGet, "/api/views/Z_V_ZMES_T_001/packaging-counts?productionOrders=1", nil),
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code < http.StatusBadRequest {
			t.Fatalf("station pass-through still available: method=%s path=%s status=%d", request.Method, request.URL.Path, response.Code)
		}
	}
}

func TestViewOptionsRoute(t *testing.T) {
	f := &fakeStore{}
	r := httptest.NewRecorder()
	registerRoutes(newTestServer(f)).ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/views/ZSGV_ZSD124/options", nil))
	var result store.ViewOptionsResult
	if err := json.NewDecoder(r.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if r.Code != http.StatusOK || len(result.Items) != 1 || result.Items[0] != "5000公司" {
		t.Fatalf("status=%d result=%+v", r.Code, result)
	}
	f.err = errors.New("mongo unavailable")
	r = httptest.NewRecorder()
	registerRoutes(newTestServer(f)).ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/views/ZSGV_ZSD124/options", nil))
	if r.Code != http.StatusInternalServerError {
		t.Fatalf("store error status=%d body=%s", r.Code, r.Body.String())
	}
}

func TestRetiredDeliveryRoutesDoNotReadMongoDB(t *testing.T) {
	h := &server{store: &store.Store{}, sync: newSyncManager()}
	mux := registerRoutes(h)
	for _, suffix := range []string{"", "/all", "/detail?id=removed", "/stats", "/options?field=BZTXT", "/stream"} {
		r := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/views/ZSGV_ZSD46N_SO_KK"+suffix, nil)
		mux.ServeHTTP(r, req)
		want := http.StatusBadRequest
		if strings.HasPrefix(suffix, "/options") {
			want = http.StatusNotFound
		}
		if r.Code != want {
			t.Errorf("retired endpoint %s status=%d, want %d", suffix, r.Code, want)
		}
	}
}

func TestStationPreviewRouteUsesLightweightList(t *testing.T) {
	f := &fakeStore{}
	r := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/views/Z_V_ZMES_T_001?page=1&pageSize=20&preview=true", nil)
	req.SetPathValue("viewID", "Z_V_ZMES_T_001")
	newTestServer(f).viewList(r, req)
	if r.Code != http.StatusOK || !f.gotPreview || f.gotPage != 1 || f.gotPageSize != 20 {
		t.Fatalf("status=%d preview=%t page=%d size=%d", r.Code, f.gotPreview, f.gotPage, f.gotPageSize)
	}
}

func TestSCSStreamRouteParsesSCSFilters(t *testing.T) {
	f := &fakeStore{}
	r := httptest.NewRecorder()
	registerRoutes(newTestServer(f)).ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/views/SCS_DOA/stream?judgment=%E6%98%AF&acceptedDateFrom=2026-09-01&enrichmentStatus=success", nil))
	if r.Code != http.StatusOK || f.gotViewID != "SCS_DOA" {
		t.Fatalf("status=%d view=%q", r.Code, f.gotViewID)
	}
	if f.gotViewFilters.Judgment != "是" || f.gotViewFilters.AcceptedDateFrom != "2026-09-01" || f.gotViewFilters.EnrichmentStatus != "success" {
		t.Fatalf("filters=%+v", f.gotViewFilters)
	}
	if !strings.Contains(r.Header().Get("Content-Type"), "text/tab-separated-values") {
		t.Fatalf("content type=%q", r.Header().Get("Content-Type"))
	}
}

func TestBOMStreamRouteRejectsUnboundedQuery(t *testing.T) {
	f := &fakeStore{}
	r := httptest.NewRecorder()
	registerRoutes(newTestServer(f)).ServeHTTP(
		r,
		httptest.NewRequest(http.MethodGet, "/api/views/ZSGV_ZSD124/stream", nil),
	)
	if r.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want %d", r.Code, http.StatusBadRequest)
	}
	if !strings.Contains(r.Body.String(), "未限定范围的查询已禁用") {
		t.Fatalf("body=%q", r.Body.String())
	}
}

func TestDefaultServerPortMatchesDevelopmentProxy(t *testing.T) {
	t.Setenv("PORT", "")
	if port := getenv("PORT", "18080"); port != "18080" {
		t.Fatalf("default port=%q, want 18080", port)
	}
}

func TestRegisterRoutesKeepsDocumentedPaths(t *testing.T) {
	h := newTestServer(&fakeStore{})
	mux := registerRoutes(h)
	paths := []struct{ method, path string }{
		{http.MethodGet, "/api/faults/by-sns"}, {http.MethodGet, "/api/faults/by-orders"},
		{http.MethodGet, "/api/orders/all"}, {http.MethodGet, "/api/views/ZSGV_ZSD124"},
		{http.MethodGet, "/api/views/ZSGV_ZSD124/detail?id=x"}, {http.MethodGet, "/api/views/ZSGV_ZSD124/stats"},
		{http.MethodPost, "/api/sync/incremental"}, {http.MethodGet, "/api/sync/status"},
	}
	for _, route := range paths {
		t.Run(route.method+route.path, func(t *testing.T) {
			req := httptest.NewRequest(route.method, route.path, nil)
			rr := httptest.NewRecorder()
			mux.ServeHTTP(rr, req)
			if rr.Code == http.StatusNotFound {
				t.Fatalf("route %s %s returned 404", route.method, route.path)
			}
		})
	}
}
