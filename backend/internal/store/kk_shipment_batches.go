package store

import (
	"context"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type KKShipmentBatch struct {
	SalesOrder     string  `json:"salesOrder"`
	DeliveryNumber string  `json:"deliveryNumber"`
	DeliveryItem   string  `json:"deliveryItem"`
	ShipmentDate   string  `json:"shipmentDate"`
	CustomerID     string  `json:"customerId"`
	CustomerName   string  `json:"NAME_ZU,omitempty"`
	MaterialNumber string  `json:"materialNumber"`
	Model          string  `json:"model"`
	Quantity       float64 `json:"quantity"`
}

func (s *Store) KKShipmentBatches(ctx context.Context, dateFrom, dateTo string) ([]KKShipmentBatch, error) {
	filter := kkDeliveryFilter(KKDeliveryFilters{DateTo: dateTo})
	filter["VBELN"] = bson.M{"$regex": "^XNC"}
	// Share the cumulative shipment batch key and earliest valid WADAT.
	pipeline := kkShipmentBatchPipeline(filter)
	group := pipeline[1][0].Value.(bson.M)
	group["customerNames"] = bson.M{"$addToSet": bson.M{"$trim": bson.M{
		"input": bson.M{"$convert": bson.M{"input": "$NAME_ZU", "to": "string", "onError": "", "onNull": ""}},
	}}}
	from, _ := time.Parse("2006-01-02", dateFrom)
	pipeline = append(pipeline,
		bson.D{{Key: "$match", Value: bson.M{"date": bson.M{"$gte": from}, "qty": bson.M{"$gt": 0}}}},
		bson.D{{Key: "$sort", Value: bson.D{{Key: "date", Value: 1}, {Key: "_id", Value: 1}}}},
	)
	cursor, err := s.kkDeliveries.Aggregate(ctx, pipeline, options.Aggregate().SetAllowDiskUse(true))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	items := []KKShipmentBatch{}
	batches := []kkShipmentBatch{}
	for cursor.Next(ctx) {
		var row struct {
			ID struct {
				SalesOrder string `bson:"salesOrder"`
				Delivery   string `bson:"delivery"`
				Item       string `bson:"item"`
			} `bson:"_id"`
			Quantity      float64 `bson:"qty"`
			Date          time.Time
			Customers     []string
			CustomerNames []string `bson:"customerNames"`
			Materials     []string
			Serials       []string
		}
		if err := cursor.Decode(&row); err != nil {
			return nil, err
		}
		item := KKShipmentBatch{
			SalesOrder: row.ID.SalesOrder, DeliveryNumber: row.ID.Delivery, DeliveryItem: row.ID.Item,
			ShipmentDate: row.Date.UTC().Format("2006-01-02"), Quantity: row.Quantity,
		}
		if len(row.Customers) == 1 {
			item.CustomerID = row.Customers[0]
		}
		for _, name := range row.CustomerNames {
			if strings.TrimSpace(name) == "" {
				continue
			}
			if item.CustomerName != "" {
				item.CustomerName = ""
				break
			}
			item.CustomerName = name
		}
		if len(row.Materials) == 1 {
			item.MaterialNumber = row.Materials[0]
		}
		items = append(items, item)
		batches = append(batches, kkShipmentBatch{SalesOrder: item.SalesOrder, Material: item.MaterialNumber, Quantity: item.Quantity, Serials: row.Serials})
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	models, err := s.resolveKKShipmentModels(ctx, batches, &KKShipmentStats{})
	if err != nil {
		return nil, err
	}
	for i, model := range models {
		items[i].Model = model
	}
	return items, nil
}
