//go:build windows

package notify

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestToastXMLEscapes(t *testing.T) {
	doc := toastXML("Batterie faible : <M6> & co", `Niveau : 5 % "bas"`)
	if err := xml.Unmarshal([]byte(doc), new(struct{})); err != nil {
		t.Fatalf("invalid XML: %v\n%s", err, doc)
	}
	if !strings.Contains(doc, "&lt;M6&gt; &amp; co") {
		t.Fatalf("title not escaped: %s", doc)
	}
}
