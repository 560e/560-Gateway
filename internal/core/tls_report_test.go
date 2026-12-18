package core

import (
	"crypto/x509"
	"encoding/asn1"
	"testing"
)

func TestTLSReport(t *testing.T) {
	for _, v := range []struct {
		data []byte
		want int
	}{
		{[]byte{0, 6, 0, 1, 7, 0, 1, 8}, 2},
		{[]byte{0, 3, 0, 5, 9}, -1},
		{[]byte{0, 2, 0, 0}, -1},
		{[]byte{0}, -1},
		{[]byte{0, 9, 1}, -1},
	} {
		raw, _ := asn1.Marshal(v.data)
		if countSCTs(raw) != v.want {
			t.Fatal(v)
		}
	}
	if r := describeTLS(&x509.Certificate{}); r.EmbeddedSCTs != 0 || len(r.SHA256) != 64 {
		t.Fatal(r)
	}
}
