// copy_test.go — keeps this node copy of the guardrail byte-identical to the gateway's
// (P2P-AI-Gateways/Go/internal/guardrail). Two modules cannot share one package without a new module dependency, so
// the file is copied; this test fails when the copies drift, so the two sides never decide or hash differently
// (NIST AU-10: one audit format). Skipped when the gateway tree is not next to this one (a lone node checkout).
package guardrail

import (
	"bytes"
	"os"
	"testing"
)

func TestNodeCopyIsIdentical(t *testing.T) {
	for _, f := range []string{"guardrail.go", "guardrail_test.go"} {
		theirs, err := os.ReadFile("../../../../P2P-AI-Gateways/Go/internal/guardrail/" + f)
		if os.IsNotExist(err) {
			t.Skip("gateway tree not present")
		}
		if err != nil {
			t.Fatal(err)
		}
		ours, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(ours, theirs) {
			t.Fatalf("%s differs from the gateway copy: copy it again", f)
		}
	}
}
