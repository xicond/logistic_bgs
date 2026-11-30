package main

import (
	"path"
	"strings"

	"logistic_bgs/apps/auth/models"
)

// ResolveRequiredPermission determines the necessary RBAC permission slug for a given HTTP method and requested URI.
// If the path does not require any specific RBAC permission (e.g. public or authentication-only), it returns an empty string.
func ResolveRequiredPermission(method, uri string) string {
	method = strings.ToUpper(strings.TrimSpace(method))

	// Strip query parameters (?token=... or ?page=1)
	p := uri
	if idx := strings.Index(p, "?"); idx != -1 {
		p = p[:idx]
	}

	// Canonicalize and clean path to prevent traversal or normalization bypasses (e.g. //api/v1/users, /api/v1//users)
	p = path.Clean(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}

	// Strip leading /api and /v1 segments cleanly
	p = strings.TrimPrefix(p, "/api")
	p = path.Clean(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	p = strings.TrimPrefix(p, "/v1")
	p = path.Clean(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	path := p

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
	if strings.HasPrefix(path, "/quotations/import-jobs") || path == "/quotations/import-pdf" || path == "/quotations/xls" {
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

	// Clients reference list endpoint requires valid authentication but any permission
	if path == "/clients/list" {
		return ""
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

	// Invoices CRUD
	if strings.HasPrefix(path, "/invoices") {
		switch method {
		case "GET", "HEAD":
			return models.PermInvoiceRead
		case "POST", "PUT", "PATCH":
			return models.PermInvoiceWrite
		case "DELETE":
			return models.PermInvoiceDelete
		default:
			return models.PermInvoiceRead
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
