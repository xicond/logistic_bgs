package services

import (
	"context"
	"fmt"
	"strings"

	"logistic_bgs/apps/server/models"
)

// init registers the SQLite mock route matcher for unit tests running against SQLite.
// This is strictly inside a _test.go file so it is NEVER compiled into production builds.
func init() {
	testRouteMatcherHook = sqliteTestRouteMatcher
}

func sqliteTestRouteMatcher(
	_ context.Context,
	quotations []models.Quotation,
	activities []models.Activity,
	client *models.Client,
	routesByID map[uint]*models.QuotationRoute,
) (map[uint]*models.QuotationRoute, map[uint]*expiredRouteMeta, []string) {
	matchedMap := make(map[uint]*models.QuotationRoute, len(activities))
	expiredMap := make(map[uint]*expiredRouteMeta)
	var warnings []string

	// Phase 1: Match within valid date range
	for _, q := range quotations {
		if len(q.Routes) == 0 {
			continue
		}
		routeCommodityMap := make(map[uint]models.StringArray, len(q.Routes))
		for j := range q.Routes {
			routeCommodityMap[q.Routes[j].RouteID] = q.Commodity
		}

		for _, act := range activities {
			if matchedMap[act.ID] != nil {
				continue
			}
			if !isCommodityMatch(q.Commodity, act.Category) {
				continue
			}
			if !isActivityWithinQuotationDateRange(act, q) {
				continue
			}

			shipmentLower := strings.ToLower(strings.TrimSpace(act.Shipment))
			var targetRouteType = models.RouteDomestic
			if strings.Contains(shipmentLower, "export") {
				targetRouteType = models.RouteExport
			} else if strings.Contains(shipmentLower, "import") {
				targetRouteType = models.RouteImport
			}
			if r := matchRouteTestFallback(q.Routes, targetRouteType, act.FromLocation, act.ToLocation, act.FromPostCode, act.ToPostCode, act.Category, act.AWBSMU, act.Method, routeCommodityMap, client); r != nil {
				matchedMap[act.ID] = routesByID[r.RouteID]
			}
		}
	}

	// Phase 2: For activities that did not match active date quotation, search expired routes
	for _, q := range quotations {
		if len(q.Routes) == 0 {
			continue
		}
		routeCommodityMap := make(map[uint]models.StringArray, len(q.Routes))
		for j := range q.Routes {
			routeCommodityMap[q.Routes[j].RouteID] = q.Commodity
		}

		for _, act := range activities {
			if matchedMap[act.ID] != nil {
				continue
			}
			if !isCommodityMatch(q.Commodity, act.Category) {
				continue
			}

			shipmentLower := strings.ToLower(strings.TrimSpace(act.Shipment))
			var targetRouteType = models.RouteDomestic
			if strings.Contains(shipmentLower, "export") {
				targetRouteType = models.RouteExport
			} else if strings.Contains(shipmentLower, "import") {
				targetRouteType = models.RouteImport
			}
			if r := matchRouteTestFallback(q.Routes, targetRouteType, act.FromLocation, act.ToLocation, act.FromPostCode, act.ToPostCode, act.Category, act.AWBSMU, act.Method, routeCommodityMap, client); r != nil {
				matchedMap[act.ID] = routesByID[r.RouteID]

				actDate := act.StartDate
				if actDate == nil {
					actDate = act.DueDate
				}
				actDay := ""
				if actDate != nil {
					actDay = actDate.Format("2006-01-02")
				}

				validityStr := "no validity date"
				validityDay := ""
				if q.ValidityDate != nil && !q.ValidityDate.IsZero() {
					validityStr = q.ValidityDate.String()
					if len(validityStr) >= 10 {
						validityDay = validityStr[:10]
					}
				}

				isExpired := models.IsExpiredQuotationStatus(q.Status) || models.IsArchivedQuotationStatus(q.Status)
				if !isExpired && validityDay != "" && actDay != "" && actDay > validityDay {
					isExpired = true
				}

				if isExpired {
					warnMsg := fmt.Sprintf("Activity %s (%s -> %s): Quotation %s has expired (Validity: %s). Pricing is displayed for reference only; cannot be selected for invoice.", act.InstructionNo, act.FromLocation, act.ToLocation, q.QuotationNo, validityStr)
					expiredMap[act.ID] = &expiredRouteMeta{
						RouteID:     r.RouteID,
						QuotationID: q.QuotationID,
						QuotationNo: q.QuotationNo,
						ValidityStr: validityStr,
						Warning:     warnMsg,
					}
					warnings = append(warnings, warnMsg)
				}
			}
		}
	}

	return matchedMap, expiredMap, warnings
}

func isCityMatchTestFallback(city1, city2 string) bool {
	c1 := strings.ToLower(strings.TrimSpace(city1))
	c2 := strings.ToLower(strings.TrimSpace(city2))
	if c1 == "" || c2 == "" {
		return false
	}
	if c1 == c2 {
		return true
	}
	if strings.Contains(c1, "/") {
		for _, part := range strings.Split(c1, "/") {
			if isCityMatchTestFallback(strings.TrimSpace(part), c2) {
				return true
			}
		}
	}
	if strings.Contains(c2, "/") {
		for _, part := range strings.Split(c2, "/") {
			if isCityMatchTestFallback(c1, strings.TrimSpace(part)) {
				return true
			}
		}
	}
	return false
}

func matchRouteTestFallback(
	routes []models.QuotationRoute,
	rType models.RouteType,
	from, to string,
	fromPostCode, toPostCode *string,
	actCategory string,
	actAWBSMU string,
	actMethod string,
	routeCommodityMap map[uint]models.StringArray,
	client *models.Client,
) *models.QuotationRoute {
	trimmedFrom := strings.TrimSpace(from)
	trimmedTo := strings.TrimSpace(to)
	var trimmedFromPost string
	if fromPostCode != nil {
		trimmedFromPost = strings.TrimSpace(*fromPostCode)
	}
	var trimmedToPost string
	if toPostCode != nil {
		trimmedToPost = strings.TrimSpace(*toPostCode)
	}

	prefCarriers := ExtractPreferredCarrierCodes(actAWBSMU)
	trimmedMethod := strings.TrimSpace(actMethod)

	isBaseEligible := func(r *models.QuotationRoute) bool {
		if r.RouteType != rType {
			return false
		}
		if routeCommodityMap != nil {
			if qComm, ok := routeCommodityMap[r.RouteID]; ok {
				if !isCommodityMatch(qComm, actCategory) {
					return false
				}
			}
		}
		return true
	}

	isCarrierPriorityMatch := func(r *models.QuotationRoute, priority int) bool {
		rCarrier := strings.TrimSpace(r.CarrierCode)
		if len(prefCarriers) > 0 {
			if priority == 1 {
				for _, pc := range prefCarriers {
					if strings.EqualFold(rCarrier, pc) {
						return true
					}
				}
				return false
			}
			// priority == 2: fallback to activities.method
			return trimmedMethod != "" && strings.EqualFold(rCarrier, trimmedMethod)
		}
		if priority == 2 {
			return false
		}
		if rType == models.RouteExport && client != nil && client.CarrierCode != nil && *client.CarrierCode != "" {
			if !strings.EqualFold(rCarrier, strings.TrimSpace(*client.CarrierCode)) {
				return false
			}
		}
		return true
	}

	type matchComboChecker func(r *models.QuotationRoute, reverse bool) bool

	combos := []matchComboChecker{
		// 1. OriginPostCode - DestPostCode
		func(r *models.QuotationRoute, reverse bool) bool {
			rOrigPost := strings.TrimSpace(r.OriginPostCode)
			rDestPost := strings.TrimSpace(r.DestPostCode)
			if rOrigPost == "" || rDestPost == "" {
				return false
			}
			if !reverse {
				return trimmedFromPost != "" && trimmedToPost != "" &&
					strings.EqualFold(rOrigPost, trimmedFromPost) && strings.EqualFold(rDestPost, trimmedToPost)
			}
			return trimmedToPost != "" && trimmedFromPost != "" &&
				strings.EqualFold(rOrigPost, trimmedToPost) && strings.EqualFold(rDestPost, trimmedFromPost)
		},
		// 2. OriginPostCode - DestinationName
		func(r *models.QuotationRoute, reverse bool) bool {
			rOrigPost := strings.TrimSpace(r.OriginPostCode)
			rDest := strings.TrimSpace(r.DestinationName)
			if rOrigPost == "" || rDest == "" {
				return false
			}
			if !reverse {
				return trimmedFromPost != "" && trimmedTo != "" &&
					strings.EqualFold(rOrigPost, trimmedFromPost) && isCityMatchTestFallback(rDest, trimmedTo)
			}
			return trimmedToPost != "" && trimmedFrom != "" &&
				strings.EqualFold(rOrigPost, trimmedToPost) && isCityMatchTestFallback(rDest, trimmedFrom)
		},
		// 3. OriginName - DestPostCode
		func(r *models.QuotationRoute, reverse bool) bool {
			rOrig := strings.TrimSpace(r.OriginName)
			rDestPost := strings.TrimSpace(r.DestPostCode)
			if rOrig == "" || rDestPost == "" {
				return false
			}
			if !reverse {
				return trimmedFrom != "" && trimmedToPost != "" &&
					isCityMatchTestFallback(rOrig, trimmedFrom) && strings.EqualFold(rDestPost, trimmedToPost)
			}
			return trimmedTo != "" && trimmedFromPost != "" &&
				isCityMatchTestFallback(rOrig, trimmedTo) && strings.EqualFold(rDestPost, trimmedFromPost)
		},
		// 4. OriginName - DestinationName
		func(r *models.QuotationRoute, reverse bool) bool {
			rOrig := strings.TrimSpace(r.OriginName)
			rDest := strings.TrimSpace(r.DestinationName)
			if rOrig == "" || rDest == "" {
				return false
			}
			if !reverse {
				return trimmedFrom != "" && trimmedTo != "" &&
					isCityMatchTestFallback(rOrig, trimmedFrom) && isCityMatchTestFallback(rDest, trimmedTo)
			}
			return trimmedTo != "" && trimmedFrom != "" &&
				isCityMatchTestFallback(rOrig, trimmedTo) && isCityMatchTestFallback(rDest, trimmedFrom)
		},
	}

	for carrierPriority := 1; carrierPriority <= 2; carrierPriority++ {
		for _, check := range combos {
			for i := range routes {
				r := &routes[i]
				if isBaseEligible(r) && isCarrierPriorityMatch(r, carrierPriority) && check(r, false) {
					return r
				}
			}
			for i := range routes {
				r := &routes[i]
				if isBaseEligible(r) && isCarrierPriorityMatch(r, carrierPriority) && r.Viseverse && check(r, true) {
					return r
				}
			}
		}
	}

	return nil
}
