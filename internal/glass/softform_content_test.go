//go:build linux && payload && eve_native && tsv01_pilot && !eve_glass_primary

package glass

import (
	"strings"
	"testing"
)

func TestReaderMeasuredPagination(t *testing.T) {
	defer lockPainter()()
	const tail = "End of the article."
	detail := &AppReply{AppContent: AppContent{Paragraphs: []string{
		strings.Repeat("Café and apples from the orchards above town. ", 85),
		strings.Repeat("unbroken", 130),
		"",
		tail,
		"",
	}}}
	for _, size := range [][2]int{{800, 382}, {688, 754}} {
		pages := readerPagination(detail, size[0], size[1], 174)
		var body strings.Builder
		for i, page := range pages {
			if len(page) == 0 {
				t.Fatalf("blank page %d", i)
			}
			for _, line := range page {
				if line.y < 18 || line.y+18 > size[1] || softWidth(softFace(27, false), line.text) > size[0] {
					t.Fatalf("line outside the page at %v: %+v", size, line)
				}
				body.WriteString(strings.ReplaceAll(line.text, " ", ""))
			}
		}
		if len(pages) < 2 || body.String() != strings.Join(strings.Fields(strings.Join(detail.Paragraphs, " ")), "") {
			t.Fatal("pagination lost text at a paragraph or page boundary")
		}
		last := pages[len(pages)-1]
		if last[len(last)-1].text != tail {
			t.Fatal("the last page did not include the article ending")
		}
	}
}
