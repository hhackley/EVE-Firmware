package house

import (
	"image"
	"testing"
	"time"
)

func TestPatternFrameFreshnessAndAdmission(t *testing.T) {
	p := VideoFixture()
	if p.Open(4) != 0 || p.Open(3) != 0 {
		t.Fatal("unauthorized or unavailable admission")
	}
	token := p.Open(1)
	dst := image.NewRGBA(image.Rect(0, 0, 16, 9))
	if token == 0 || p.Open(2) != 0 || p.Present(token, dst, dst.Rect) || p.Poll(token) != "Viewing" || !p.Present(token, dst, dst.Rect) {
		t.Fatal("admission, single owner, or first frame boundary")
	}
	p.at = time.Now().Add(-frameLifetime)
	if p.Present(token, dst, dst.Rect) || p.Poll(token) != "Interrupted" || p.frame != nil {
		t.Fatal("stale frame was re-used")
	}
	replacement := p.Open(1)
	p.Close(token)
	if replacement == 0 || replacement == token || p.Poll(replacement) != "Viewing" || p.Present(token, dst, dst.Rect) {
		t.Fatal("obsolete handle affected replacement")
	}
	p.cameras[0].Display = false
	if p.Present(replacement, dst, dst.Rect) || p.Poll(replacement) != "Interrupted" || p.frame != nil {
		t.Fatal("continued presentation denied too late")
	}
}
