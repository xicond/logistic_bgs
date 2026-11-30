package main

import (
	"testing"

	"logistic_bgs/apps/auth/models"
)

func TestResolveRequiredPermission(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		uri      string
		expected string
	}{
		// Clients
		{"GET clients list reference (any permission)", "GET", "/api/v1/clients/list", ""},
		{"GET clients list reference with query", "GET", "/api/v1/clients/list?nama=Gold&client_id=1", ""},
		{"GET clients", "GET", "/api/v1/clients", models.PermClientRead},
		{"GET client by ID", "GET", "/api/v1/clients/123", models.PermClientRead},
		{"POST client", "POST", "/api/v1/clients", models.PermClientWrite},
		{"PUT client", "PUT", "/api/v1/clients/123", models.PermClientWrite},
		{"PATCH client", "PATCH", "/api/v1/clients/123", models.PermClientWrite},
		{"DELETE client", "DELETE", "/api/v1/clients/123", models.PermClientDelete},

		// Customers
		{"GET customers", "GET", "/api/v1/customers", "customer:read"},
		{"POST customers", "POST", "/api/v1/customers", "customer:write"},
		{"DELETE customers", "DELETE", "/api/v1/customers/5", "customer:delete"},

		// Quotations
		{"GET quotations", "GET", "/api/v1/quotations?page=1&limit=10", models.PermQuotationRead},
		{"POST quotations", "POST", "/api/v1/quotations", models.PermQuotationWrite},
		{"DELETE quotation", "DELETE", "/api/v1/quotations/99", models.PermQuotationDelete},
		{"POST quotation import PDF", "POST", "/api/v1/quotations/import-pdf", models.PermQuotationImport},
		{"GET quotation import jobs", "GET", "/api/v1/quotations/import-jobs", models.PermQuotationImport},
		{"GET quotation import progress (stream)", "GET", "/api/v1/quotations/import-progress/job-abc", ""},

		// Activities
		{"GET activities", "GET", "/v1/activities", models.PermActivityRead},
		{"POST activity", "POST", "/v1/activities", models.PermActivityWrite},
		{"DELETE activity", "DELETE", "/v1/activities/1", models.PermActivityDelete},

		// Proforma
		{"GET proforma generate", "GET", "/api/v1/proforma/generate", models.PermProformaRead},
		{"POST proforma generate", "POST", "/api/v1/proforma/generate", models.PermProformaGenerate},

		// Invoices
		{"GET invoices", "GET", "/api/v1/invoices", models.PermInvoiceRead},
		{"POST invoice", "POST", "/api/v1/invoices", models.PermInvoiceWrite},
		{"DELETE invoice", "DELETE", "/api/v1/invoices/1", models.PermInvoiceDelete},

		// Users & RBAC
		{"GET users", "GET", "/api/v1/users", models.PermUserLoginRead},
		{"POST users", "POST", "/api/v1/users", models.PermUserLoginWrite},
		{"DELETE users", "DELETE", "/api/v1/users/1", models.PermUserLoginDelete},
		{"GET roles", "GET", "/api/v1/roles", models.PermUserLoginRead},
		{"GET permissions", "GET", "/api/v1/permissions", models.PermUserLoginRead},
		{"POST role-permissions", "POST", "/api/v1/role-permissions", models.PermUserLoginWrite},
		{"DELETE user-roles", "DELETE", "/api/v1/user-roles/1/2", models.PermUserLoginDelete},

		// Public / ping
		{"GET ping", "GET", "/api/ping", ""},
		{"GET healthz", "GET", "/healthz", ""},
		{"POST auth login", "POST", "/api/v1/auth/login", ""},

		// Path normalization & bypass prevention tests
		{"GET users with double slash prefix", "GET", "//api/v1/users", models.PermUserLoginRead},
		{"GET users with double slash between segments", "GET", "/api/v1//users", models.PermUserLoginRead},
		{"GET users with dot-dot traversal", "GET", "/api/v1/../v1/users", models.PermUserLoginRead},
		{"GET roles with trailing slash", "GET", "/api/v1/roles/", models.PermUserLoginRead},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actual := ResolveRequiredPermission(tc.method, tc.uri)
			if actual != tc.expected {
				t.Errorf("ResolveRequiredPermission(%q, %q) = %q, expected %q", tc.method, tc.uri, actual, tc.expected)
			}
		})
	}
}
