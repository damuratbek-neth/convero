package main

import "testing"

func TestProductionStartupRequiresLedger(t *testing.T) {
	db, err := openProductionDB("")
	if err == nil || db != nil {
		t.Fatal("empty database url started")
	}
}
