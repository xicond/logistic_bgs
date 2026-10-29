package models

import "encoding/json"

// Entity defines the allowed domain model types for generic pagination.
type Entity interface {
	Activity | Invoice | Quotation | Client | User
}

// Pagination represents generic paginated results for any domain Entity.
type Pagination[T Entity] struct {
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
	Data  []T   `json:"data"`
}

// MarshalJSON serializes the Pagination payload including both "data" and "items" fields
// to maintain dual-compatibility across diverse API clients and frontend consumers.
func (p Pagination[T]) MarshalJSON() ([]byte, error) {
	type Alias Pagination[T]
	items := p.Data
	if items == nil {
		items = []T{}
	}
	return json.Marshal(&struct {
		Alias
		Items []T `json:"items"`
	}{
		Alias: Alias(p),
		Items: items,
	})
}

// UnmarshalJSON deserializes paginated JSON payloads supporting either "data" or "items" keys.
func (p *Pagination[T]) UnmarshalJSON(data []byte) error {
	type Alias Pagination[T]
	aux := struct {
		*Alias
		Items []T `json:"items"`
	}{
		Alias: (*Alias)(p),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if len(p.Data) == 0 && len(aux.Items) > 0 {
		p.Data = aux.Items
	}
	return nil
}

// NewPagination constructs a generic Pagination[T] instance with safe empty slice default.
func NewPagination[T Entity](total int64, page, limit int, data []T) Pagination[T] {
	if data == nil {
		data = []T{}
	}
	return Pagination[T]{
		Total: total,
		Page:  page,
		Limit: limit,
		Data:  data,
	}
}

// Backward-compatible type aliases for domain entities
type ActivityPagination = Pagination[Activity]
type InvoicePagination = Pagination[Invoice]
type QuotationPagination = Pagination[Quotation]
type ClientPagination = Pagination[Client]
type UserPagination = Pagination[User]

