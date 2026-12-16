package layout

const (
	InputWidth    = 660
	InputHeight   = 52
	InsightWidth  = 354
	InsightHeight = 468
)

type Rect struct{ X, Y, W, H int }

// Coordinates are relative to the active display's work area, in DIP.
// Reserve Insight space even when hidden so Tab never moves the editor.
func Floating(width, height, content int) (Rect, Rect) {
	margin := min(16, width/10, height/10)
	right := min(InsightWidth, width/3)
	room := width - right - 3*margin
	w := min(InputWidth, room)
	x := min((width-w)/2, margin+room-w)
	y := min(height*3/5, max(margin, height-370-margin))
	h := min(max(InputHeight, content), height-y-margin)
	detailHeight := min(InsightHeight, height-2*margin)
	return Rect{x, y, w, h}, Rect{width - margin - right, height - margin - detailHeight, right, detailHeight}
}
