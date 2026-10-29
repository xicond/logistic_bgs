package models_test

import (
	"testing"

	"logistic_bgs/pkg/models"
)

func TestMatchPermission_Invoice(t *testing.T) {
	tests := []struct {
		pattern  string
		target   string
		expected bool
	}{
		// Wildcard all
		{models.PermAll, models.PermInvoiceRead, true},
		{models.PermAll, models.PermInvoiceWrite, true},
		{models.PermAll, models.PermInvoiceDelete, true},
		{models.PermAll, models.PermInvoiceAll, true},

		// Invoice wildcard
		{models.PermInvoiceAll, models.PermInvoiceRead, true},
		{models.PermInvoiceAll, models.PermInvoiceWrite, true},
		{models.PermInvoiceAll, models.PermInvoiceDelete, true},
		{models.PermInvoiceAll, "invoice:custom", true},
		{models.PermInvoiceAll, "quotation:read", false},

		// Exact matches
		{models.PermInvoiceRead, models.PermInvoiceRead, true},
		{models.PermInvoiceWrite, models.PermInvoiceWrite, true},
		{models.PermInvoiceDelete, models.PermInvoiceDelete, true},

		// Mode dependency: write implies read
		{models.PermInvoiceWrite, models.PermInvoiceRead, true},

		// Non-matches
		{models.PermInvoiceRead, models.PermInvoiceWrite, false},
		{models.PermInvoiceRead, models.PermInvoiceDelete, false},
		{models.PermInvoiceDelete, models.PermInvoiceRead, false},
		{models.PermInvoiceDelete, models.PermInvoiceWrite, false},
	}

	for _, tt := range tests {
		got := models.MatchPermission(tt.pattern, tt.target)
		if got != tt.expected {
			t.Errorf("MatchPermission(%q, %q) = %v; expected %v", tt.pattern, tt.target, got, tt.expected)
		}
	}
}

func TestGetHierarchicalPermissionCandidates_Invoice(t *testing.T) {
	// Candidate for invoice:write must include "*", "invoice:*", "invoice:write"
	candidatesWrite := models.GetHierarchicalPermissionCandidates(models.PermInvoiceWrite)
	assertContains(t, candidatesWrite, "*")
	assertContains(t, candidatesWrite, "invoice:*")
	assertContains(t, candidatesWrite, "invoice:write")

	// Candidate for invoice:read must include "*", "invoice:*", "invoice:write", "invoice:read"
	candidatesRead := models.GetHierarchicalPermissionCandidates(models.PermInvoiceRead)
	assertContains(t, candidatesRead, "*")
	assertContains(t, candidatesRead, "invoice:*")
	assertContains(t, candidatesRead, "invoice:write")
	assertContains(t, candidatesRead, "invoice:read")

	// Candidate for invoice:delete must include "*", "invoice:*", "invoice:delete"
	candidatesDelete := models.GetHierarchicalPermissionCandidates(models.PermInvoiceDelete)
	assertContains(t, candidatesDelete, "*")
	assertContains(t, candidatesDelete, "invoice:*")
	assertContains(t, candidatesDelete, "invoice:delete")
}

func assertContains(t *testing.T, slice []string, val string) {
	t.Helper()
	for _, item := range slice {
		if item == val {
			return
		}
	}
	t.Errorf("expected slice %v to contain %q", slice, val)
}
