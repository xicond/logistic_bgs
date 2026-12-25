package services_test

import (
	"context"
	"testing"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/apps/server/services"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuotationService_List_LocationFilter_OneWayRegionAndViseverse(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	seed := func(no, orig, dest string, viseverse bool) {
		q := models.Quotation{
			ClientName:     "PT Test",
			QuotationNo:    no,
			ShippingMethod: "Air Domestic",
			Status:         models.QuotationStatusAccepted,
			Routes: []models.QuotationRoute{
				{
					RouteName:       orig + " - " + dest,
					RouteType:       models.RouteDomestic,
					OriginName:      orig,
					DestinationName: dest,
					Viseverse:       viseverse,
				},
			},
		}
		require.NoError(t, dbInstance.DB.Create(&q).Error)
	}

	seed("Q-JKT-SUB-ONEWAY", "Jakarta", "Surabaya", false)
	seed("Q-JKT-DPS-VV", "Jakarta", "Denpasar", true)
	seed("Q-JABO-SUB", "Jabodetabek", "Surabaya", false)
	seed("Q-JADE-BDG", "Jadetabek", "Bandung", false)
	seed("Q-JABOT-MED", "Jabotabek", "Medan", true)

	listNos := func(orig, dest string) []string {
		res, err := svc.List(ctx, models.QuotationFilter{
			OriginName:      orig,
			DestinationName: dest,
			Page:            1,
			Limit:           50,
		})
		require.NoError(t, err)
		out := make([]string, 0, len(res.Data))
		for _, q := range res.Data {
			out = append(out, q.QuotationNo)
		}
		return out
	}

	// 1. One-way expansion: filter jakarta matches Jabodetabek, Jadetabek, Jabotabek + exact Jakarta
	assert.ElementsMatch(t,
		[]string{"Q-JKT-SUB-ONEWAY", "Q-JKT-DPS-VV", "Q-JABO-SUB", "Q-JADE-BDG", "Q-JABOT-MED"},
		listNos("jakarta", ""),
	)

	// 2. NOT reversed: filter jabodetabek must NOT show Jakarta-only routes
	assert.ElementsMatch(t,
		[]string{"Q-JABO-SUB"},
		listNos("jabodetabek", ""),
	)

	// 3. Jadetabek excludes Bogor; Jabotabek excludes Depok; Jabodetabek includes both
	assert.ElementsMatch(t, []string{"Q-JABO-SUB", "Q-JABOT-MED"}, listNos("bogor", ""))
	assert.ElementsMatch(t, []string{"Q-JABO-SUB", "Q-JADE-BDG"}, listNos("depok", ""))

	// 4. Viseverse swap on origin + dest
	assert.ElementsMatch(t, []string{"Q-JKT-DPS-VV"}, listNos("Denpasar", "Jakarta"))
	assert.Empty(t, listNos("Surabaya", "Jakarta"))

	// 5. Combined viseverse + one-way regional expansion
	assert.ElementsMatch(t, []string{"Q-JABOT-MED"}, listNos("Medan", "Bogor"))
	assert.Empty(t, listNos("Medan", "Depok"))
}
