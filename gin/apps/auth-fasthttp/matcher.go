package main

import (
	"strings"

	"logistic_bgs/pkg/models"
)

// ResolveRequiredPermission determines the necessary RBAC permission slug for a given HTTP method and requested URI.
// If the path does not require any specific RBAC permission (e.g. public or authentication-only), it returns an empty string.
func ResolveRequiredPermission(method, uri string) string {
	method = strings.ToUpper(strings.TrimSpace(method))

	// Strip query parameters (?token=... or ?page=1)
	path := uri
	if idx := strings.Index(path, "?"); idx != -1 {
		path = path[:idx]
	}

	// Normalize leading path prefixes
	path = strings.TrimPrefix(path, "/api")
	path = strings.TrimPrefix(path, "/v1")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	// Public / Health check / ping endpoints
	if path == "/ping" || path == "/healthz" || path == "/gateway-healthz" {
		return ""
	}

	// Auth microservice endpoints (handled by auth service directly)
	if strings.HasPrefix(path, "/auth/") {
		return ""
	}

	// Quotation import SSE progress endpoint requires valid authentication but no special slug
	if strings.HasPrefix(path, "/quotations/import-progress") {
		return ""
	}

	// Quotation import endpoints
	if strings.HasPrefix(path, "/quotations/import-jobs") || path == "/quotations/import-pdf" {
		return models.PermQuotationImport
	}

	// Quotations CRUD
	if strings.HasPrefix(path, "/quotations") {
		switch method {
		case "GET", "HEAD":
			return models.PermQuotationRead
		case "POST", "PUT", "PATCH":
			return models.PermQuotationWrite
		case "DELETE":
			return models.PermQuotationDelete
		default:
			return models.PermQuotationRead
		}
	}

	// Clients CRUD
	if strings.HasPrefix(path, "/clients") {
		switch method {
		case "GET", "HEAD":
			return models.PermClientRead
		case "POST", "PUT", "PATCH":
			return models.PermClientWrite
		case "DELETE":
			return models.PermClientDelete
		default:
			return models.PermClientRead
		}
	}

	// Customers CRUD (synonym / support for customer slugs)
	if strings.HasPrefix(path, "/customers") {
		switch method {
		case "GET", "HEAD":
			return "customer:read"
		case "POST", "PUT", "PATCH":
			return "customer:write"
		case "DELETE":
			return "customer:delete"
		default:
			return "customer:read"
		}
	}

	// Activities CRUD
	if strings.HasPrefix(path, "/activities") {
		switch method {
		case "GET", "HEAD":
			return models.PermActivityRead
		case "POST", "PUT", "PATCH":
			return models.PermActivityWrite
		case "DELETE":
			return models.PermActivityDelete
		default:
			return models.PermActivityRead
		}
	}

	// Proforma invoice endpoints
	if strings.HasPrefix(path, "/proforma") {
		switch method {
		case "GET", "HEAD":
			return models.PermProformaRead
		case "POST", "PUT", "PATCH":
			return models.PermProformaGenerate
		case "DELETE":
			return models.PermProformaAll
		default:
			return models.PermProformaRead
		}
	}

	// Reports endpoints
	if strings.HasPrefix(path, "/reports") {
		switch method {
		case "GET", "HEAD":
			return models.PermReportRead
		case "POST", "PUT", "PATCH":
			return models.PermReportGenerate
		case "DELETE":
			return models.PermReportDelete
		default:
			return models.PermReportRead
		}
	}

	// Users & RBAC administration endpoints (/users, /roles, /permissions, /role-permissions, /user-roles)
	if strings.HasPrefix(path, "/users") ||
		strings.HasPrefix(path, "/roles") ||
		strings.HasPrefix(path, "/permissions") ||
		strings.HasPrefix(path, "/role-permissions") ||
		strings.HasPrefix(path, "/user-roles") {
		switch method {
		case "GET", "HEAD":
			return models.PermUserLoginRead
		case "POST", "PUT", "PATCH":
			return models.PermUserLoginWrite
		case "DELETE":
			return models.PermUserLoginDelete
		default:
			return models.PermUserLoginRead
		}
	}

	return ""
}
