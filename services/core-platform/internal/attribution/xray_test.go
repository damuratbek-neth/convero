package attribution

import (
	"context"
	"testing"
)

func TestFixtureXRayDoesNotInventCtwaClid(t *testing.T) {
	row, err := Fixture{}.XRay(context.Background(), "11111111-1111-1111-1111-111111111111")
	if err != nil {
		t.Fatal(err)
	}
	if row.CtwaClid != "" || row.SpendCents != 120000 || row.Chats != 40 || row.UnattributedCAPIGap != 2 {
		t.Fatalf("%+v", row)
	}
	if _, err = (Fixture{}).XRay(context.Background(), "99999999-9999-9999-9999-999999999999"); err == nil {
		t.Fatal("missing workspace")
	}
}
