package main

import (
	"os"
	"testing"
)

// SQLGARDEN_SIGNED_APP names a signed, notarized sql.garden.app to check
// that a real release passes checkMacSignature (compared with itself).
func TestCheckMacSignatureOnSignedApp(t *testing.T) {
	app := os.Getenv("SQLGARDEN_SIGNED_APP")
	if app == "" {
		t.Skip("set SQLGARDEN_SIGNED_APP to a signed sql.garden.app")
	}
	if teamID(app) == "" {
		t.Fatal("no TeamIdentifier")
	}
	if err := checkMacSignature(app, app); err != nil {
		t.Fatal(err)
	}
}
