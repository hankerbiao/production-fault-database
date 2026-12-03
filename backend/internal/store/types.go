package store

import (
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

type Store struct {
	client              *mongo.Client
	db                  *mongo.Database
	repairs             *mongo.Collection
	orders              *mongo.Collection
	kkDeliveries        *mongo.Collection
	views               map[string]*mongo.Collection
	bomCacheMu          sync.RWMutex
	bomCache            map[string]bomStreamCacheEntry
	companyOrderCacheMu sync.Mutex
	companyOrderCacheAt time.Time
	companyOrderCache   []string
	orderOptionsCacheMu sync.Mutex
	orderOptionsCacheAt time.Time
	orderOptionsCache   map[string]OrderOptionsResult
	viewOptionsCacheMu  sync.Mutex
	viewOptionsCacheAt  time.Time
	viewOptionsCache    map[string]ViewOptionsResult
	scsDevicesMu        sync.Mutex
	scsDevicesExpires   time.Time
	scsDevicesSnapshot  []SCSDevice
	dataStatusCacheMu   sync.Mutex
	dataStatusCacheAt   time.Time
	dataStatusCache     DataStatus
}

// SyncRun is intentionally flexible because the Python orchestration runtime
// owns the stage summary schema while Go exposes it verbatim to the API.
type SyncRun bson.M

type bomStreamCacheEntry struct {
	data      []byte
	expiresAt time.Time
}

type Filters struct {
	Keyword, HostBarcode, DefectResponsibility, NGStation, SalesOrder, ProductionOrder string
	SNS, ProductionOrders, SalesOrders, DateFrom, DateTo, Station, ProductModel        string
	TimeField, Company5000, NonCriticalMaterialSerial, MaterialCode                    string
}
type OrderFilters struct {
	Keyword, Source, GSTRSFrom, GSTRSTo                                                                   string
	SalesOrder, ProductionOrder, SerialNumber, ProductModel, Customer, Base, DateFrom, DateTo, OrderScope string
	ShipmentDateFrom, ShipmentDateTo, Company5000                                                         string
	IncludeReversalFlag                                                                                   bool
	ShipmentOnly, Overseas                                                                                bool
}

type Fault struct {
	ID                   string    `json:"id"`
	HostBarcode          string    `json:"hostBarcode"`
	SerialNumber         string    `json:"serialNumber"`
	ErrorCode            string    `json:"errorCode"`
	FaultDescription     string    `json:"faultDescription"`
	ErrorDescription     string    `json:"errorDescription"`
	ReviewProblem        string    `json:"reviewProblem"`
	DefectResponsibility string    `json:"defectResponsibility"`
	RepairAt             time.Time `json:"repairAt"`
	ReadBy               string    `json:"readBy"`
	RepairPerson         string    `json:"repairPerson"`
	SalesOrder           string    `json:"salesOrder"`
	ProductionOrder      string    `json:"productionOrder"`
	PlannedStartDate     string    `json:"plannedStartDate"`
	MaterialCode         string    `json:"materialCode"`
	MaterialDescription  string    `json:"materialDescription"`
	NGStation            string    `json:"ngStation"`
	RetestStation        string    `json:"retestStation"`
	RepairRemarks        string    `json:"repairRemarks"`
	Raw                  bson.M    `json:"raw,omitempty"`
}

type FaultSN struct {
	ProductionOrder string `json:"productionOrder"`
	SerialNumber    string `json:"serialNumber"`
}

type Field struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
}
type FaultDetail struct {
	Fault  Fault   `json:"fault"`
	Fields []Field `json:"fields"`
	Raw    bson.M  `json:"raw"`
}
type ListResult struct {
	Items    []Fault `json:"items"`
	Page     int     `json:"page"`
	PageSize int     `json:"pageSize"`
	Total    int64   `json:"total"`
}
type StatsResult struct {
	Total                         int64  `json:"total"`
	WithError                     int64  `json:"withError"`
	WithRepairPerson              int64  `json:"withRepairPerson"`
	WithMaterialCode              int64  `json:"withMaterialCode"`
	WithNonCriticalMaterialSerial int64  `json:"withNonCriticalMaterialSerial"`
	SalesOrders                   int64  `json:"salesOrders"`
	ProductionOrders              int64  `json:"productionOrders"`
	HostBarcodes                  int64  `json:"hostBarcodes"`
	MissingSalesOrder             int64  `json:"missingSalesOrder"`
	MissingProductionOrder        int64  `json:"missingProductionOrder"`
	DataStartDate                 string `json:"dataStartDate"`
	DataEndDate                   string `json:"dataEndDate"`
	LatestSyncedAt                string `json:"latestSyncedAt"`
}

type Order struct {
	ID                  string  `json:"id"`
	Source              string  `json:"source"`
	AUFNR               string  `json:"aufnr"`
	SalesOrder          string  `json:"salesOrder"`
	CustomerID          string  `json:"customerId"`
	FinalUser           string  `json:"finalUser"`
	MaterialDescription string  `json:"materialDescription"`
	ProductionModel     string  `json:"productionModel"`
	InventoryLocation   string  `json:"inventoryLocation"`
	PlannedStartDate    string  `json:"plannedStartDate"`
	OrderQuantity       float64 `json:"orderQuantity"`
	StorageQuantity     float64 `json:"storageQuantity"`
	// These fields are intentionally pointers.  An omitted field means the
	// source did not provide the actual-shipment contract; it must not be
	// confused with an actual zero quantity or a false company flag.
	ShipmentDate     *string  `json:"shipmentDate,omitempty"`
	ShipmentQuantity *float64 `json:"shipmentQuantity,omitempty"`
	Is5000Company    *bool    `json:"is5000Company,omitempty"`
	RecordCount      int      `json:"recordCount"`
	ReversalFlag     string   `json:"reversalFlag,omitempty"`
	Raw              bson.M   `json:"raw,omitempty"`
}
type OrderDetail struct {
	Order  Order   `json:"order"`
	Fields []Field `json:"fields"`
	Raw    bson.M  `json:"raw"`
}
type OrderListResult struct {
	Items    []Order `json:"items"`
	Page     int     `json:"page"`
	PageSize int     `json:"pageSize"`
	Total    int64   `json:"total"`
}

const MaxBulkQueryRows = 10000
const MaxOrderQueryRows = MaxBulkQueryRows
const MaxViewQueryRows = MaxBulkQueryRows
const MaxSCSStreamRows = 250000
const MaxOrderOptionValues = 20000

var bomStreamFields = []string{"id", "AUFNR_1", "AUART", "VBELN_EX", "GSTRS", "GSTRS_DATE", "MENGE_A", "MATNR", "LGORT", "BUDAT_MKPF", "MAKTX", "BWART", "CXFLG"}
var tsvSanitizer = strings.NewReplacer("\t", " ", "\r", " ", "\n", " ")

type OrderStatsResult struct {
	Total           int64   `json:"total"`
	SalesOrders     int64   `json:"salesOrders"`
	DataStartDate   string  `json:"dataStartDate"`
	DataEndDate     string  `json:"dataEndDate"`
	LatestSyncedAt  string  `json:"latestSyncedAt"`
	SG              int64   `json:"sg"`
	KK              int64   `json:"kk"`
	OrderQuantity   float64 `json:"orderQuantity"`
	MachineQuantity float64 `json:"machineQuantity"`
	StorageQuantity float64 `json:"storageQuantity"`
}
type OrderModelsResult struct {
	Items []string `json:"items"`
}

type OrderCustomerIDsResult struct {
	Items []string `json:"items"`
}

type ViewOptionsResult struct {
	Items []string `json:"items"`
}

type OrderOptionsResult struct {
	ProductionOrders []string `json:"productionOrders"`
	SalesOrders      []string `json:"salesOrders"`
	MaterialNumbers  []string `json:"materialNumbers"`
	ProductModels    []string `json:"productModels"`
	Bases            []string `json:"bases"`
	CustomerIDs      []string `json:"customerIds"`
}

type ViewFilters struct {
	Keyword, From, To                                                                  string
	DateFrom, DateTo, StationCode, SN, ProductionOrder, SalesOrder, Base, ProductModel string
	TimeField                                                                          string
	HeadOrder, ItemOrder, HeadSN, ItemSN, MaterialCode, OrderType, CPX                 string
	MissingSalesOrder                                                                  bool
	DOACode, DOAType, Status, Customer, ServiceOrder                                   string
	ChangeType, PartNumber, PartSN, Operator, NeedReturn, Revoked                      string
	Company5000                                                                        string
	Judgment, EnrichmentStatus, AcceptedDateFrom, AcceptedDateTo                       string
}
type ViewListResult struct {
	Items    []bson.M `json:"items"`
	Page     int      `json:"page"`
	PageSize int      `json:"pageSize"`
	Total    int64    `json:"total"`
	HasMore  bool     `json:"hasMore,omitempty"`
	Preview  bool     `json:"preview,omitempty"`
}

type KKDeliveryFilters struct {
	DateFrom       string
	DateTo         string
	SalesOrder     string
	MaterialNumber string
	CustomerNumber string
	Plant          string
	SN             string
}

type KKDelivery struct {
	ID             string `bson:"_id" json:"id"`
	SalesOrder     string `bson:"VBELN" json:"VBELN"`
	MaterialNumber string `bson:"MATNR" json:"MATNR"`
	DeliveryDate   string `bson:"WADAT" json:"WADAT"`
	DataDate       string `bson:"DATUM" json:"DATUM"`
	CustomerNumber string `bson:"KUNNR" json:"KUNNR"`
	CustomerName   string `bson:"NAME_ZU" json:"NAME_ZU,omitempty"`
	Plant          string `bson:"WERKS" json:"WERKS"`
	DeviceSerial   string `bson:"SERNR" json:"SERNR"`
	SN             string `bson:"SN" json:"SN"`
}

type KKDeliveryListResult struct {
	Items           []KKDelivery `json:"items"`
	Page            int          `json:"page"`
	PageSize        int          `json:"pageSize"`
	Total           int64        `json:"total"`
	CollectionEmpty bool         `json:"collectionEmpty"`
}
type ViewStatsResult struct {
	Total                          int64    `json:"total"`
	SalesOrders                    int64    `json:"salesOrders"`
	ProductionOrders               int64    `json:"productionOrders"`
	MissingSalesOrder              int64    `json:"missingSalesOrder"`
	MissingProductionOrder         int64    `json:"missingProductionOrder"`
	MissingProductionOrderDistinct int64    `json:"missingProductionOrderDistinct"`
	DataStartDate                  string   `json:"dataStartDate"`
	DataEndDate                    string   `json:"dataEndDate"`
	LatestSyncedAt                 string   `json:"latestSyncedAt"`
	ByType                         []bson.M `json:"byType,omitempty"`
	ByStatus                       []bson.M `json:"byStatus,omitempty"`
	ByJudgment                     []bson.M `json:"byJudgment,omitempty"`
	LatestAcceptedAt               string   `json:"latestAcceptedAt,omitempty"`
	LatestCreatedAt                string   `json:"latestCreatedAt,omitempty"`
	Is5000Count                    int64    `json:"is5000Count,omitempty"`
}
type ViewDetailResult struct {
	Item   bson.M  `json:"item"`
	Fields []Field `json:"fields"`
}
type DataStatus struct {
	SalesOrdersLastSyncedAt    string `json:"salesOrdersLastSyncedAt"`
	FaultsLastSyncedAt         string `json:"faultsLastSyncedAt"`
	StationRecordsLastSyncedAt string `json:"stationRecordsLastSyncedAt"`
	SerialBindingsLastSyncedAt string `json:"serialBindingsLastSyncedAt"`
	BOMPostingsLastSyncedAt    string `json:"bomPostingsLastSyncedAt"`
	SCSDoaLastSyncedAt         string `json:"scsDoaLastSyncedAt"`
	SCSChangeLastSyncedAt      string `json:"scsChangeLastSyncedAt"`
	SCSDoaRecordCount          int64  `json:"scsDoaRecordCount"`
	SCSChangeRecordCount       int64  `json:"scsChangeRecordCount"`
}

var documentedViews = map[string]struct {
	collection   string
	dateField    string
	searchFields []string
	orderFields  []string
}{
	"ZSGV_ZSD124":        {"order_bom_postings_sap", "GSTRS_DATE", []string{"MBLNR", "MJAHR", "ZEILE", "MATNR", "AUFNR_1", "VBELN_EX", "KUNNR", "NAME1"}, []string{"GSTRS_DATE", "GSTRS", "MBLNR", "MJAHR", "ZEILE"}},
	"ZSGV_ZPP_SERNOLIST": {"serial_bindings_sap", "", []string{"ZCODE_HEAD", "ZCODE_ITEM", "AUFNR_HEAD", "AUFNR_ITEM", "PRODH"}, []string{"ZCODE_HEAD", "ZCODE_ITEM", "AUFNR_HEAD", "AUFNR_ITEM"}},
	"Z_V_ZMES_T_001":     {"station_records_sales_orders_sap", "GSTRS", []string{"HISTROYID", "PCODE", "OCODE", "AUFNR", "SPEC", "OPERATION", "GSTRS", "ACTUAL_START_TIME", "ACTUAL_END_TIME"}, []string{"ACTUAL_START_TIME", "HISTROYID", "SPEC_TIME"}},
	"SCS_DOA":            {"scs_doa_records", "declare_time", []string{"doa_code", "doa_type", "declare_reason", "service_uid", "status", "doa_judge", "customer_uid", "sugon_sn", "spare_part_sn", "product_name", "review_name", "detail_problem", "problem_conclusion", "declare_uid", "business_unit", "acceptance_uid"}, []string{"declare_time", "doa_code"}},
	"SCS_CHANGE":         {"scs_change_records", "create_time", []string{"so_code", "customer_name", "device_sn", "change_type", "part_number", "part_sn", "part_name", "original_code", "remark", "operator", "is_5000_company"}, []string{"create_time", "so_code"}},
}

var viewAllProjections = map[string]bson.M{
	"ZSGV_ZSD124": {
		"_id": 1, "_source_key": 1, "AUFNR_1": 1, "AUART": 1, "VBELN_EX": 1, "GSTRS": 1, "GSTRS_DATE": 1, "MENGE_A": 1,
		"MATNR": 1, "MAKTX": 1, "LGORT": 1, "WERKS": 1, "BUDAT_MKPF": 1, "KUNNR": 1, "NAME1": 1,
	},
	"Z_V_ZMES_T_001": {
		"_id": 1, "_source_key": 1, "PCODE": 1, "AUFNR": 1, "KDAUF": 1,
		"GSTRS": 1, "SPEC": 1, "SPEC_DESC": 1, "OPERATION": 1, "ACTUAL_START_TIME": 1,
		"ACTUAL_END_TIME": 1, "MAKTX_TH": 1, "LGORT": 1, "LINE_CODE": 1,
	},
}

const viewListIndexName = "api_view_list_order"
const bomStreamCacheTTL = 60 * time.Second
const bomStreamCacheMaxBytes = 64 << 20
const companyOrderCacheTTL = 10 * time.Minute
const orderOptionsCacheTTL = 10 * time.Minute
const viewOptionsCacheTTL = 10 * time.Minute
const dataStatusCacheTTL = 30 * time.Second

// Bulk and board queries use these narrow projections; detail endpoints read
// the complete source document separately.
var repairListProjection = bson.M{
	"_source_key": 1, "PCODE": 1, "ZMCOD1": 1, "ERROR_CODE": 1, "ZGZMS": 1, "ERROR_MSG": 1, "RPDESC": 1, "ZZRFL": 1,
	"ZWXDT": 1, "ZDATE_WX": 1, "ZDATE": 1, "ZTIME": 1, "ZUSER": 1, "U_FIX": 1, "VBELN": 1, "AUFNR": 1, "GSTRS": 1, "MATNR": 1, "RECORD01REPAIRM": 1, "MAKTX": 1, "ZNGGZ": 1, "RETEST_STATION": 1, "FIX_REMARKS": 1, "_synced_at": 1,
}

var orderListProjection = bson.M{
	"source": 1, "aufnr": 1, "record_count": 1, "order_quantity": 1, "storage_quantity": 1,
	"data.VBELN": 1, "data.KID": 1, "data.NAME1_ZU": 1, "data.MAKTX": 1, "data.MAKTX_TH": 1, "data.LGORT": 1, "data.GSTRS": 1, "data.GAMNG": 1, "data.WMENG": 1,
	"data.IF_L6": 1, "data.ZSTAT": 1, "data.AUART": 1,
	"data.shipmentDate": 1, "data.shipment_date": 1, "data.actualShipmentDate": 1, "data.actual_shipment_date": 1,
	"data.WADAT_IST": 1, "data.SHIPMENT_DATE": 1,
	"data.shipmentQuantity": 1, "data.shipment_quantity": 1, "data.actualShipmentQuantity": 1, "data.actual_shipment_quantity": 1,
	"data.LFIMG": 1, "data.SHIPMENT_QUANTITY": 1,
	"data.is5000Company": 1, "data.is_5000_company": 1, "data.company5000": 1, "data.IS_5000_COMPANY": 1,
	"shipmentDate": 1, "shipment_date": 1, "actualShipmentDate": 1, "actual_shipment_date": 1, "WADAT_IST": 1, "SHIPMENT_DATE": 1,
	"shipmentQuantity": 1, "shipment_quantity": 1, "actualShipmentQuantity": 1, "actual_shipment_quantity": 1, "LFIMG": 1, "SHIPMENT_QUANTITY": 1,
	"is5000Company": 1, "is_5000_company": 1, "company5000": 1, "IS_5000_COMPANY": 1,
	"data.出厂日期": 1, "data.生产日期": 1, "data.FACTORY_DATE": 1, "data.保修结束日期": 1, "data.质保到期日": 1, "data.WARRANTY_END_DATE": 1,
	"records.GAMNG": 1, "records.WMENG": 1,
}
