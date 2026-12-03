package main

import (
	"context"
	"io"

	"go.mongodb.org/mongo-driver/bson"
	"production-fault-gateway/internal/store"
)

// storeAPI is the HTTP-facing store contract. Keeping the complete contract
// here makes unsupported endpoints compile-time errors instead of runtime
// type assertions in individual handlers.
type storeAPI interface {
	ExportRows(context.Context, string, []string) ([]bson.M, error)
	ExportVersion(context.Context) (map[string]string, error)
	Ping(context.Context) error
	DataStatus(context.Context) (store.DataStatus, error)
	SyncRun(context.Context, string) (store.SyncRun, error)
	LatestSyncRun(context.Context) (store.SyncRun, error)
	LatestTaskSyncRun(context.Context, string, bool) (store.SyncRun, error)
	SyncRuns(context.Context, int) ([]store.SyncRun, error)
	List(context.Context, store.Filters, int, int, bool) (store.ListResult, error)
	FaultSNs(context.Context, store.Filters) ([]store.FaultSN, error)
	FaultRowsBySNS(context.Context, []string, string, string, string, string) ([]bson.M, error)
	FaultDetail(context.Context, string) (store.FaultDetail, error)
	Stats(context.Context, store.Filters) (store.StatsResult, error)
	Orders(context.Context, store.OrderFilters, int, int, bool) (store.OrderListResult, error)
	OrdersAll(context.Context, store.OrderFilters) (store.OrderListResult, error)
	OrderDetail(context.Context, string) (store.OrderDetail, error)
	OrderStats(context.Context, store.OrderFilters) (store.OrderStatsResult, error)
	OrderModels(context.Context, string) (store.OrderModelsResult, error)
	OrderCustomerIDs(context.Context) (store.OrderCustomerIDsResult, error)
	OrderOptions(context.Context, string) (store.OrderOptionsResult, error)
	ViewOptions(context.Context, string, string) (store.ViewOptionsResult, error)
	ViewList(context.Context, string, store.ViewFilters, int, int, bool, bool) (store.ViewListResult, error)
	ViewListAll(context.Context, string, store.ViewFilters) (store.ViewListResult, error)
	ViewBOMStream(context.Context, store.ViewFilters, io.Writer) error
	ViewSCSStream(context.Context, string, store.ViewFilters, io.Writer) error
	SCSDevices(context.Context, store.SCSDeviceFilters, int, int) (store.SCSDevicePage, error)
	ViewDetail(context.Context, string, string) (store.ViewDetailResult, error)
	ViewStats(context.Context, string, store.ViewFilters) (store.ViewStatsResult, error)
	KKDeliveryRecords(context.Context, store.KKDeliveryFilters, int, int) (store.KKDeliveryListResult, error)
	KKDeliverySNs(context.Context, []string) ([]string, error)
	KKDeliveryStream(context.Context, store.KKDeliveryFilters, io.Writer) error
	KKDeliveryDetail(context.Context, string) (bson.M, error)
	KKShipmentBatches(context.Context, string, string) ([]store.KKShipmentBatch, error)
	KKCumulativeDeliveries(context.Context, string) (store.KKCumulativeResult, error)
	KKDeliveryShipmentStats(context.Context, store.KKDeliveryFilters) (store.KKShipmentStats, error)
}
