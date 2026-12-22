package dtos

import "logistic_bgs/apps/server/models"

// ClientShipmentRequest defines per-shipment billing configuration payload for a client.
type ClientShipmentRequest struct {
	Shipment      models.ShipmentType     `json:"shipment" validate:"required,oneof=export import domestic"`
	WeightType    *models.WeightType      `json:"weight_type" validate:"omitempty,oneof=net gross troyounce"`
	TroyounceRate *float64                `json:"troyounce_rate" validate:"omitempty,gte=0"`
	InstCombine   *models.InstCombineType `json:"inst_combine" validate:"omitempty,oneof=split_flat base_additional unique_trip_commodity_precedence"`
}

// ClientRequest defines the unified schema for client create and update request payloads.
type ClientRequest struct {
	Nama        *string                 `json:"nama" validate:"omitempty,min=2,max=255"`
	BillToName  *string                 `json:"bill_to_name" validate:"omitempty,max=255"`
	NPWP        *string                 `json:"npwp" validate:"omitempty,max=64"`
	Kurs        *models.KursType        `json:"kurs" validate:"omitempty,oneof=kmk jisdor ondemand"`
	Alamat      *string                 `json:"alamat" validate:"omitempty,max=1000"`
	CarrierCode *string                 `json:"carrier_code" validate:"omitempty,max=32"`
	Shipments   []ClientShipmentRequest `json:"shipments" validate:"omitempty,dive"`
}

// ClientReferenceItem defines the minimal projection for dropdowns and autocompletes.
type ClientReferenceItem struct {
	ClientID uint            `json:"client_id"`
	Nama     string          `json:"nama"`
	Kurs     models.KursType `json:"kurs"`
}

// ClientReferenceFilter specifies the query parameters for filtering reference clients.
type ClientReferenceFilter struct {
	ClientID *uint  `form:"client_id" json:"client_id"`
	Nama     string `form:"nama" json:"nama"`
	Page     int    `form:"page" json:"page"`
	Limit    int    `form:"limit" json:"limit"`
}

// ClientReferenceResult wraps paginated reference items and total count.
type ClientReferenceResult struct {
	Items []ClientReferenceItem `json:"items"`
	Total int64                 `json:"total"`
	Page  int                   `json:"page"`
	Limit int                   `json:"limit"`
}
