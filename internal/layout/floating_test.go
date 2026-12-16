package layout

import "testing"

func TestFloating(t *testing.T) {
	for _, size := range [][2]int{{1123, 599}, {1280, 720}, {1440, 900}, {1920, 1080}, {800, 480}} {
		w, h := size[0], size[1]
		a, b := Floating(w, h, 52)
		tall, right := Floating(w, h, 500)
		if a.X < 0 || a.X+a.W >= b.X || b.X+b.W > w || b.Y < 0 || b.Y+b.H > h || tall.Y+tall.H > h || a.H != 52 || a.Y != tall.Y || a.X != tall.X || right != b {
			t.Errorf("%v: %+v %+v %+v", size, a, tall, b)
		}
		if w >= 1440 && a.X != (w-a.W)/2 {
			t.Errorf("expected centered input at width %d", w)
		}
	}
}
