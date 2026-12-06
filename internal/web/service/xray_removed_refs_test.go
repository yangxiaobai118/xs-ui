package service

import (
	"strings"
	"testing"
)

func TestCheckRemovedTemplateReferences(t *testing.T) {
	previous := `{
		"outbounds":[{"tag":"direct"},{"tag":"blocked"},{"tag":"proxy"}],
		"routing":{"balancers":[{"tag":"bal"}],"rules":[{"outboundTag":"proxy"}]}
	}`
	removedReferenced := `{
		"outbounds":[{"tag":"direct"},{"tag":"blocked"}],
		"routing":{"rules":[{"outboundTag":"proxy"}]}
	}`
	if err := checkRemovedTemplateReferences(previous, removedReferenced); err == nil || !strings.Contains(err.Error(), "removed outbound") {
		t.Fatalf("referenced removal error = %v", err)
	}

	removedUnused := `{
		"outbounds":[{"tag":"direct"},{"tag":"blocked"}],
		"routing":{"rules":[{"outboundTag":"direct"}]}
	}`
	if err := checkRemovedTemplateReferences(previous, removedUnused); err != nil {
		t.Fatalf("unused removal rejected: %v", err)
	}

	balancerPrevious := `{
		"outbounds":[{"tag":"direct"}],
		"routing":{"balancers":[{"tag":"bal"}],"rules":[{"balancerTag":"bal"}]}
	}`
	balancerRemoved := `{
		"outbounds":[{"tag":"direct"}],
		"routing":{"rules":[{"balancerTag":"bal"}]}
	}`
	if err := checkRemovedTemplateReferences(balancerPrevious, balancerRemoved); err == nil || !strings.Contains(err.Error(), "removed balancer") {
		t.Fatalf("balancer removal error = %v", err)
	}

	dynamic := `{
		"outbounds":[{"tag":"direct"},{"tag":"blocked"}],
		"routing":{"rules":[{"outboundTag":"subscription-tag"}]}
	}`
	if err := checkRemovedTemplateReferences(`{"outbounds":[{"tag":"direct"},{"tag":"blocked"},{"tag":"proxy"}]}`, dynamic); err != nil {
		t.Fatalf("runtime tag rejected: %v", err)
	}
}
