package secret

import "testing"

func TestBox_DecryptsOnlyWithTheSameKey(t *testing.T) {
	box, err := NewBox(NewKey())
	if err != nil {
		t.Fatal(err)
	}
	encrypted := box.Encrypt("Geheim-äöü")
	if encrypted == "Geheim-äöü" {
		t.Fatal("the text was not encrypted")
	}
	if plain, err := box.Decrypt(encrypted); err != nil || plain != "Geheim-äöü" {
		t.Errorf("got %q (error %v), want the original text", plain, err)
	}
	other, err := NewBox(NewKey())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Decrypt(encrypted); err == nil {
		t.Error("another key decrypted the text")
	}
}

func TestNewBox_RejectsBadKeys(t *testing.T) {
	for _, key := range []string{"", "kein base64!", "a3Vyeg=="} {
		if _, err := NewBox(key); err == nil {
			t.Errorf("key %q was accepted", key)
		}
	}
}
