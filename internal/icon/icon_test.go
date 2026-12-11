package icon

import (
	"bytes"
	"image/png"
	"testing"
)

func TestIcons(t *testing.T) {
	redness := map[Sign]int{}
	for _, sign := range []Sign{Off, Soon, Live} {
		for _, badge := range []Badge{NoBadge, Paused, Problem} {
			img, err := png.Decode(bytes.NewReader(PNG(sign, badge)))
			if err != nil {
				t.Fatalf("%d/%d: %v", sign, badge, err)
			}
			if img.Bounds() != logo().Bounds() {
				t.Fatalf("%d/%d: %v", sign, badge, img.Bounds())
			}
			r, g, _, _ := img.At(64, 10).RGBA()
			redness[sign] = int(r>>8) - int(g>>8)
		}
	}
	// Off is grey; Soon keeps some red; Live is the full red logo.
	if !(redness[Off] == 0 && redness[Soon] > 10 && redness[Live] > redness[Soon]) {
		t.Fatalf("redness off/soon/live = %v", redness)
	}
	if got := ico(PNG(Off, NoBadge), 128); got[2] != 1 || got[6] != 128 {
		t.Fatal("bad ICO header")
	}
}
