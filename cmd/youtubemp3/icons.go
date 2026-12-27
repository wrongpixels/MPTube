//go:build windows

package main

import "github.com/lxn/walk"

type iconKind int

const (
	iconNone iconKind = iota
	iconPaste
	iconFolder
	iconDownload
	iconCancel
	iconRetry
	iconSun
	iconMoon
	iconScissors
	iconGlobe
)

// moonPoints is the crescent of the theme mark: the outer arc of the moon and the bite that makes it one,
// on the same 16×16 design as the other marks. It is a polyline because a polyline is what the canvas
// draws — hardcoded rather than computed, and measured once against the ASCII it makes.
var moonPoints = [][2]int{
	{14, 11}, {13, 12}, {11, 13}, {10, 14}, {8, 14}, {6, 14}, {4, 13}, {3, 11}, {2, 9}, {2, 7},
	{3, 5}, {4, 3}, {6, 2}, {8, 2}, {8, 4}, {7, 5}, {8, 7}, {9, 9}, {11, 10}, {13, 10}, {14, 11},
}

// sunRays are the eight strokes of the sun, a design unit each, from the disc outward.
var sunRays = [][4]int{
	{8, 5, 8, 1}, {8, 11, 8, 15}, {5, 8, 1, 8}, {11, 8, 15, 8},
	{5, 5, 2, 2}, {11, 5, 14, 2}, {5, 11, 2, 14}, {11, 11, 14, 14},
}

// drawIcon paints a mark in native pixels, mapping a 16×16 design into bounds.
func drawIcon(canvas *walk.Canvas, bounds walk.Rectangle, kind iconKind, color walk.Color) {
	pen, err := walk.NewCosmeticPen(walk.PenSolid, color)
	if err != nil {
		return
	}
	defer pen.Dispose()
	size := bounds.Width
	if bounds.Height < size {
		size = bounds.Height
	}
	if size < 8 {
		size = 8
	}
	x := bounds.X + (bounds.Width-size)/2
	y := bounds.Y + (bounds.Height-size)/2
	s := func(v int) int { return v * size / 16 }
	switch kind {
	case iconPaste:
		_ = canvas.DrawRectanglePixels(pen, walk.Rectangle{X: x + s(4), Y: y + s(3), Width: s(9), Height: s(11)})
		_ = canvas.DrawRectanglePixels(pen, walk.Rectangle{X: x + s(6), Y: y + s(1), Width: s(5), Height: s(3)})
		_ = canvas.DrawLinePixels(pen, walk.Point{X: x + s(6), Y: y + s(7)}, walk.Point{X: x + s(11), Y: y + s(7)})
		_ = canvas.DrawLinePixels(pen, walk.Point{X: x + s(6), Y: y + s(10)}, walk.Point{X: x + s(10), Y: y + s(10)})
	case iconFolder:
		_ = canvas.DrawRectanglePixels(pen, walk.Rectangle{X: x + s(1), Y: y + s(5), Width: s(14), Height: s(9)})
		_ = canvas.DrawRectanglePixels(pen, walk.Rectangle{X: x + s(1), Y: y + s(3), Width: s(6), Height: s(3)})
	case iconDownload:
		cx := x + size/2
		_ = canvas.DrawLinePixels(pen, walk.Point{X: cx, Y: y + s(2)}, walk.Point{X: cx, Y: y + s(11)})
		_ = canvas.DrawLinePixels(pen, walk.Point{X: cx - s(4), Y: y + s(8)}, walk.Point{X: cx, Y: y + s(12)})
		_ = canvas.DrawLinePixels(pen, walk.Point{X: cx + s(4), Y: y + s(8)}, walk.Point{X: cx, Y: y + s(12)})
		_ = canvas.DrawLinePixels(pen, walk.Point{X: x + s(3), Y: y + s(14)}, walk.Point{X: x + s(13), Y: y + s(14)})
	case iconCancel:
		_ = canvas.DrawLinePixels(pen, walk.Point{X: x + s(4), Y: y + s(4)}, walk.Point{X: x + s(12), Y: y + s(12)})
		_ = canvas.DrawLinePixels(pen, walk.Point{X: x + s(12), Y: y + s(4)}, walk.Point{X: x + s(4), Y: y + s(12)})
	case iconRetry:
		_ = canvas.DrawRectanglePixels(pen, walk.Rectangle{X: x + s(3), Y: y + s(3), Width: s(10), Height: s(10)})
		_ = canvas.DrawLinePixels(pen, walk.Point{X: x + s(13), Y: y + s(3)}, walk.Point{X: x + s(13), Y: y + s(7)})
		_ = canvas.DrawLinePixels(pen, walk.Point{X: x + s(10), Y: y + s(7)}, walk.Point{X: x + s(13), Y: y + s(7)})
	case iconSun:
		_ = canvas.DrawEllipsePixels(pen, walk.Rectangle{X: x + s(5), Y: y + s(5), Width: s(7), Height: s(7)})
		for _, ray := range sunRays {
			_ = canvas.DrawLinePixels(
				pen,
				walk.Point{X: x + s(ray[0]), Y: y + s(ray[1])},
				walk.Point{X: x + s(ray[2]), Y: y + s(ray[3])},
			)
		}
	case iconMoon:
		points := make([]walk.Point, 0, len(moonPoints))
		for _, point := range moonPoints {
			points = append(points, walk.Point{X: x + s(point[0]), Y: y + s(point[1])})
		}
		_ = canvas.DrawPolylinePixels(pen, points)
	case iconScissors:
		// Two blades crossed over the two rings of the handles.
		_ = canvas.DrawLinePixels(pen, walk.Point{X: x + s(4), Y: y + s(1)}, walk.Point{X: x + s(10), Y: y + s(10)})
		_ = canvas.DrawLinePixels(pen, walk.Point{X: x + s(12), Y: y + s(1)}, walk.Point{X: x + s(6), Y: y + s(10)})
		_ = canvas.DrawEllipsePixels(pen, walk.Rectangle{X: x + s(2), Y: y + s(10), Width: s(4), Height: s(4)})
		_ = canvas.DrawEllipsePixels(pen, walk.Rectangle{X: x + s(9), Y: y + s(10), Width: s(4), Height: s(4)})
	case iconGlobe:
		// The world: a disc, its equator and the meridian that crosses it.
		_ = canvas.DrawEllipsePixels(pen, walk.Rectangle{X: x + s(1), Y: y + s(1), Width: s(14), Height: s(14)})
		_ = canvas.DrawLinePixels(pen, walk.Point{X: x + s(1), Y: y + s(8)}, walk.Point{X: x + s(15), Y: y + s(8)})
		_ = canvas.DrawEllipsePixels(pen, walk.Rectangle{X: x + s(5), Y: y + s(1), Width: s(6), Height: s(14)})
	}
}
