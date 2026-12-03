package main

import (
	"context"
	"net/http"
	"strings"
	"time"
)

func (s *server) kkCumulativeDeliveries(w http.ResponseWriter, r *http.Request) {
	dateTo, err := parseKKDeliveryDate(strings.TrimSpace(r.URL.Query().Get("dateTo")))
	if err != nil || dateTo == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dateTo 必须为 YYYY-MM-DD 日期"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := s.store.KKCumulativeDeliveries(ctx, dateTo)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *server) kkShipmentBatches(w http.ResponseWriter, r *http.Request) {
	filters, _, _, err := parseKKDeliveryQuery(r)
	if err != nil || filters.DateTo == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "交付日期范围无效，必须提供 dateTo"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	items, err := s.store.KKShipmentBatches(ctx, filters.DateFrom, filters.DateTo)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "无法读取 KK 实际交付批次"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dateFrom": filters.DateFrom, "dateTo": filters.DateTo, "items": items})
}
