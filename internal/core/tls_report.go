package core

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/binary"
	"encoding/hex"
	"time"
)

// Verified only refers to TLS chain and hostname verification by the Go client.
// CT log acceptance is specific to the browser and its current log list.
type TLSReport struct {
	Verified     bool
	SHA256       string
	EmbeddedSCTs int
	Expires      string
}

func describeTLS(cert *x509.Certificate) *TLSReport {
	sum := sha256.Sum256(cert.Raw)
	report := &TLSReport{Verified: true, SHA256: hex.EncodeToString(sum[:]), Expires: cert.NotAfter.UTC().Format(time.DateOnly)}
	for _, ext := range cert.Extensions {
		if ext.Id.Equal(asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 11129, 2, 4, 2}) {
			report.EmbeddedSCTs = countSCTs(ext.Value)
			break
		}
	}
	return report
}

// Count the length-delimited items without treating their signatures as verified.
func countSCTs(raw []byte) int {
	var list []byte
	rest, err := asn1.Unmarshal(raw, &list)
	if err != nil || len(rest) != 0 || len(list) < 3 || int(binary.BigEndian.Uint16(list)) != len(list)-2 {
		return -1
	}
	count := 0
	for list = list[2:]; len(list) > 0; count++ {
		if len(list) < 2 {
			return -1
		}
		size := int(binary.BigEndian.Uint16(list))
		if size == 0 || size > len(list)-2 {
			return -1
		}
		list = list[2+size:]
	}
	return count
}
