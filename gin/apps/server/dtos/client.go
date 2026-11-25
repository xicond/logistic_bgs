package dtos

import "logistic_bgs/apps/server/models"

// ClientRequest defines the unified schema for client create and update request payloads.
type ClientRequest struct {
	Nama          *string                 `json:"nama" validate:"omitempty,min=2,max=255"`
	BillToName    *string                 `json:"bill_to_name" validate:"omitempty,max=255"`
	NPWP          *string                 `json:"npwp" validate:"omitempty,max=64"`
	Kurs          *models.KursType        `json:"kurs" validate:"omitempty,oneof=kmk jisdor ondemand"`
	Alamat        *string                 `json:"alamat" validate:"omitempty,max=1000"`
	CarrierCode   *string                 `json:"carrier_code" validate:"omitempty,max=32"`
	WeightType    *models.WeightType      `json:"weight_type" validate:"omitempty,oneof=net gross troyounce"`
	TroyounceRate *float64                `json:"troyounce_rate" validate:"omitempty,gte=0"`
	InstCombine   *models.InstCombineType `json:"inst_combine" validate:"omitempty,oneof=split_flat base_additional unique_trip_commodity_precedence"`
}
