package dtos

// CreateChargeNameRequest defines the payload for creating a new standard charge name.
type CreateChargeNameRequest struct {
	Nama string `json:"nama" binding:"required" validate:"required,min=1,max=255"`
}
