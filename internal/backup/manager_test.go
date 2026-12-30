package backup

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tony-wang1990/LinkLab/internal/model"
	"github.com/tony-wang1990/LinkLab/internal/store"
)

func TestCreateDiffAndRestoreBackupWithSafetySnapshot(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "bkp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	mgr := NewManager(st)
	// Seed a policy containing a fake secret string to verify redaction
	err = st.UpsertPolicy(model.PolicyRule{
		ID: "p1", Kind: "routing", Name: "Route A", Enabled: true, Priority: 10,
		Spec: map[string]any{"action": "direct", "note": "password=mySecretValue123"}, Status: "active",
	})
	if err != nil {
		t.Fatal(err)
	}

	meta, err := mgr.CreateSnapshot("manual", "Baseline", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if !meta.Redacted || len(meta.SHA256) != 64 {
		t.Fatalf("unexpected backup meta: %+v", meta)
	}
	_, payload, found, err := st.GetBackupPayload(meta.ID)
	if err != nil || !found {
		t.Fatalf("backup payload missing: %v", err)
	}
	if strings.Contains(payload, "mySecretValue123") {
		t.Fatalf("backup leaked plaintext secret: %s", payload)
	}

	// Mutate active policies, verify diff detects removal, then restore
	if err := st.ReplaceActivePolicies(nil); err != nil {
		t.Fatal(err)
	}
	diffs, err := mgr.Diff(meta.ID)
	if err != nil || len(diffs) == 0 {
		t.Fatalf("expected non-empty diff before restore, got %+v err=%v", diffs, err)
	}

	// Restore requires explicit confirm
	if err := mgr.Restore(meta.ID, "admin", false); err == nil {
		t.Fatal("restore without confirm must fail")
	}
	if err := mgr.Restore(meta.ID, "admin", true); err != nil {
		t.Fatalf("restore failed: %v", err)
	}

	// Verify active policy restored AND pre_restore snapshot automatically created
	pols, _ := st.ListPolicies("active")
	if len(pols) != 1 || pols[0].ID != "p1" {
		t.Fatalf("policy was not restored: %+v", pols)
	}
	list, _ := st.ListBackups()
	if len(list) < 2 || list[0].Trigger != "pre_restore" {
		t.Fatalf("expected automatic pre_restore snapshot, got %+v", list)
	}
}
