package workspace

import "testing"

// Lista revisada en TASK-039: llaves, gestores de contraseñas, llaveros,
// carteras, VPN y, en la carpeta personal, el registro de Windows.
func TestDefaultSecretsReviewed(t *testing.T) {
	d, err := NewDenylist(DefaultSecretPatterns)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"keys/server.ppk", "id_ed25519_sk", "vault.kdbx", "old.kdb", "export.1pux", "a.opvault",
		"login.keychain-db", "x.keychain", "btc/wallet.dat", "office.ovpn", ".docker/config.json", ".password-store/bank.gpg", ".env"} {
		if !d.Match(p) {
			t.Errorf("%s is not a secret", p)
		}
	}
	for _, p := range []string{"src/main.go", ".env.example", "docs/keychain.md", "wallet.go"} {
		if d.Match(p) {
			t.Errorf("%s is a secret", p)
		}
	}
	h, err := NewDenylist(append(append([]string{}, DefaultSecretPatterns...), HomeSecretPatterns...))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"NTUSER.DAT", "ntuser.dat.LOG1", "NTUSER.DAT{53b39e88}.TM.blf", "ntuser.ini", "AppData/Local/x", "Library/Keychains"} {
		if !h.Match(p) {
			t.Errorf("home: %s is not a secret", p)
		}
	}
	if h.Match("Documents/ntuser.dat") || h.Match("Documents/informe.pdf") {
		t.Error("home rules must only apply at the top level")
	}
}
