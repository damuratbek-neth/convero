package tenants

import "testing"

func TestSeatsInviteGrantAndLastOwner(t *testing.T) {
	dir := &Directory{Quota: 1, ClientLimit: ClientLimit(34900)}
	dir.AddMember("agency", "us-east", "owner-1", "owner@example.com", Owner)
	dir.AddMember("agency", "us-east", "admin-1", "admin@example.com", Admin)
	before := dir.Quota
	token, err := dir.Invite("admin-1", "agency", "us-east", "member@example.com", Member)
	if err != nil || token == "" {
		t.Fatal(err)
	}
	if dir.Quota != before {
		t.Fatal("invite changed quota")
	}
	if err = dir.Accept(token, "member-1"); err != nil {
		t.Fatal(err)
	}
	if err = dir.Attach("admin-1", "agency", "client-1", "us-east", "member-1"); err != nil {
		t.Fatal(err)
	}
	visible := dir.Visible("member-1")
	if len(visible) != 2 || !contains(visible, "agency") || !contains(visible, "client-1") || contains(visible, "client-2") {
		t.Fatalf("visible %v", visible)
	}
	if err = dir.Revoke("admin-1", "agency", "member-1"); err != nil {
		t.Fatal(err)
	}
	visible = dir.Visible("member-1")
	if contains(visible, "agency") || contains(visible, "client-1") {
		t.Fatalf("revoke left %v", visible)
	}
	if err = dir.Revoke("admin-1", "agency", "owner-1"); err == nil {
		t.Fatal("last owner was removed")
	}
	refused := false
	for _, row := range dir.Audits() {
		if row.Action == "owner_removal_refused" {
			refused = true
		}
	}
	if !refused {
		t.Fatal(dir.Audits())
	}
	if _, err = dir.Invite("member-1", "agency", "us-east", "other@example.com", Member); err == nil {
		t.Fatal("member invited")
	}
	limited := &Directory{ClientLimit: ClientLimit(34900)}
	limited.AddMember("agency", "us-east", "owner-1", "owner@example.com", Owner)
	for i := 0; i < 5; i++ {
		if err = limited.Attach("owner-1", "agency", "c"+string(rune('a'+i)), "us-east", "owner-1"); err != nil {
			t.Fatal(err)
		}
	}
	if err = limited.Attach("owner-1", "agency", "sixth", "us-east", "owner-1"); err == nil {
		t.Fatal("sixth client was attached")
	}
	if limited.Quota != 0 {
		t.Fatal("attach changed quota")
	}
}

func TestGrowthAllowsOneClientWorkspace(t *testing.T) {
	if ClientLimit(12900) != 1 || ClientLimit(4900) != 0 || ClientLimit(34900) != 5 {
		t.Fatal(ClientLimit(12900), ClientLimit(4900), ClientLimit(34900))
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
