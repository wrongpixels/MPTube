//go:build windows

package main

import (
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"

	"youtubemp3/internal/uidim"
)

// Layout at 96 DPI (walk 1/96" units). Scale to pixels exactly once via uidim.Scale.
const (
	winMinW = 720
	winMinH = 520
	winW    = 760
	winH    = 560

	pagePadL = uidim.PagePadL
	pagePadT = 20
	pagePadR = 24
	pagePadB = 20
	pageGap  = 14

	headerH    = 36
	headerIcon = 32

	cardPad     = 12
	previewH    = 126
	thumbW      = uidim.ThumbWidth
	thumbH      = uidim.ThumbHeight
	labelColW   = uidim.LabelCol
	rowControlH = uidim.ButtonHeight
	urlCardH    = uidim.URLCardPad + uidim.ButtonHeight + uidim.URLCardPad

	btnH         = uidim.ButtonHeight
	btnPasteW    = uidim.PasteWidth
	btnBrowseW   = uidim.BrowseWidth
	btnCancelW   = uidim.CancelWidth
	btnDownloadW = uidim.DownloadWidth
	btnTrimW     = 124
	btnThemeW    = uidim.ThemeWidth
	btnUpdateW   = 156
	btnLangW     = 72
	// The update bar: uTube's — a line of words with one button, under the header.
	bannerH    = 52
	bannerPad  = 8
	btnBannerW = 148
	btnRetryW  = uidim.RetryWidth
	btnRevealW = uidim.RevealWidth

	progressH      = uidim.ProgressHeight
	previewTextMin = uidim.PreviewTextMin
	titleSlotH     = 40
	durationSlotH  = 18
	footerLineH    = uidim.FooterLineHeight
	footerTextH    = uidim.FooterStatusHeight
)

// darkUI is the uTube-like window. Custom paints read it, so a toggle only has to invalidate.
var darkUI bool

func setDarkUI(on bool) { darkUI = on }

func colorPage() walk.Color {
	if darkUI {
		return walk.RGB(15, 15, 15)
	}
	return walk.RGB(243, 244, 246)
}
func colorCard() walk.Color {
	if darkUI {
		return walk.RGB(39, 39, 39)
	}
	return walk.RGB(255, 255, 255)
}
func colorText() walk.Color {
	if darkUI {
		return walk.RGB(241, 241, 241)
	}
	return walk.RGB(31, 36, 46)
}
func colorMuted() walk.Color {
	if darkUI {
		return walk.RGB(170, 170, 170)
	}
	return walk.RGB(107, 114, 128)
}
func colorLabel() walk.Color {
	if darkUI {
		return walk.RGB(170, 170, 170)
	}
	return walk.RGB(75, 85, 99)
}
func colorBorder() walk.Color {
	if darkUI {
		return walk.RGB(63, 63, 63)
	}
	return walk.RGB(209, 213, 219)
}

// The blue is the app's own — the mark in the corner is blue in either theme — so the dark window uses the
// same one instead of taking another product's red.
func colorPrimary() walk.Color  { return walk.RGB(37, 99, 235) }
func colorPriHover() walk.Color { return walk.RGB(29, 88, 226) }
func colorPriDown() walk.Color  { return walk.RGB(29, 78, 216) }
func colorPriOff() walk.Color {
	if darkUI {
		return walk.RGB(52, 66, 94)
	}
	return walk.RGB(186, 193, 206)
}
func colorSec() walk.Color {
	if darkUI {
		return walk.RGB(39, 39, 39)
	}
	return walk.RGB(255, 255, 255)
}
func colorSecHover() walk.Color {
	if darkUI {
		return walk.RGB(61, 61, 61)
	}
	return walk.RGB(243, 244, 246)
}
func colorSecDown() walk.Color {
	if darkUI {
		return walk.RGB(48, 48, 48)
	}
	return walk.RGB(229, 231, 235)
}
func colorSecOff() walk.Color {
	if darkUI {
		return walk.RGB(32, 32, 32)
	}
	return walk.RGB(243, 244, 246)
}
func colorThumbWell() walk.Color {
	if darkUI {
		return walk.RGB(15, 15, 15)
	}
	return walk.RGB(31, 41, 55)
}
func colorTrack() walk.Color {
	if darkUI {
		return walk.RGB(61, 61, 61)
	}
	return walk.RGB(226, 232, 240)
}
func colorWhite() walk.Color { return walk.RGB(255, 255, 255) }

// colorField is the inside of a text field on the page; colorFieldIn the one that sits inside a card.
// uTube's dark puts its fields on the surface and digs the ones inside a surface back down to the page;
// the light theme's fields are white either way.
func colorField() walk.Color {
	if darkUI {
		return walk.RGB(39, 39, 39)
	}
	return walk.RGB(255, 255, 255)
}
func colorFieldIn() walk.Color {
	if darkUI {
		return walk.RGB(15, 15, 15)
	}
	return walk.RGB(255, 255, 255)
}

// colorGhostHover is the pill behind a title-bar action: uTube's own surface, one step off the page.
// In the light theme the page is that same step, so the pill is a shade darker than the page instead.
func colorGhostHover() walk.Color {
	if darkUI {
		return walk.RGB(39, 39, 39)
	}
	return walk.RGB(229, 231, 235)
}
func colorGhostDown() walk.Color {
	if darkUI {
		return walk.RGB(48, 48, 48)
	}
	return walk.RGB(209, 213, 219)
}
func colorFocus() walk.Color {
	if darkUI {
		return walk.RGB(59, 130, 246)
	}
	return walk.RGB(29, 78, 216)
}

type btnStyle int

const (
	styleSecondary btnStyle = iota
	stylePrimary
	// styleGhost is a action in the title bar: no box of its own, so the header is not two white slabs.
	styleGhost
)

type styledButton struct {
	a        *App
	widget   *walk.CustomWidget
	key      string
	icon     iconKind
	style    btnStyle
	backdrop walk.Color
	hover    bool
	pressed  bool
	click    func()
	canClick func() bool
	/** The title-bar actions draw the mark alone; the word is the tooltip. */
	iconOnly bool
	/** The width the button was laid out at; the face is painted at that width, whatever the row gives. */
	width int
	/** Set for a label that is not a fixed string: the update bar changes its button as the update moves. */
	text string
	/** True while a watcher is following the pointer out of this button. */
	watching bool
}

func (a *App) makeButton(key string, icon iconKind, style btnStyle, click func()) *styledButton {
	return &styledButton{a: a, key: key, icon: icon, style: style, backdrop: colorPage(), click: click}
}

func (b *styledButton) enabled() bool {
	if b.canClick != nil {
		return b.canClick()
	}
	return b.widget == nil || b.widget.Enabled()
}

func fillRectPixels(canvas *walk.Canvas, bounds walk.Rectangle, c walk.Color) error {
	brush, err := walk.NewSolidColorBrush(c)
	if err != nil {
		return err
	}
	defer brush.Dispose()
	return canvas.FillRectanglePixels(brush, bounds)
}

func (b *styledButton) paintPixels(canvas *walk.Canvas, _ walk.Rectangle) error {
	if b.widget == nil {
		return nil
	}
	bounds := b.widget.ClientBoundsPixels()
	// Always paint the full HWND first. PaintBuffered bitmaps start black;
	// GDI RoundRect does not touch the four corners outside the curve.
	if err := fillRectPixels(canvas, bounds, b.backdrop); err != nil {
		return err
	}

	enabled := b.enabled()
	ghost := b.style == styleGhost
	bg, fg, border := colorSec(), colorText(), colorBorder()
	if b.style == stylePrimary {
		fg = colorWhite()
		switch {
		case !enabled:
			bg, border = colorPriOff(), colorPriOff()
		case b.pressed:
			bg, border = colorPriDown(), colorPriDown()
		case b.hover:
			bg, border = colorPriHover(), colorPriHover()
		default:
			bg, border = colorPrimary(), colorPrimary()
		}
	} else if ghost {
		// No box until the pointer is on it, and then only the surface one step up: a title-bar action
		// that draws its own border reads as a slab next to the title, which is what these did.
		bg, border, fg = b.backdrop, colorSec(), colorMuted()
		if enabled {
			switch {
			case b.pressed:
				bg, fg = colorGhostDown(), colorText()
			case b.hover:
				bg, fg = colorGhostHover(), colorText()
			}
		}
	} else {
		switch {
		case !enabled:
			fg = colorMuted()
			bg = colorSecOff()
			border = colorBorder()
		case b.pressed:
			bg = colorSecDown()
		case b.hover:
			bg = colorSecHover()
		default:
			bg = colorSec()
		}
	}

	dpi := b.widget.DPI()
	if dpi <= 0 {
		dpi = 96
	}
	// walk hands a CustomWidget the whole row (its layout item is greedy), so a button paints at the size
	// it was asked for, centred in whatever it got. Without this the title-bar marks were 50 px tall
	// slabs: taller than the picker beside them and taller than the header they sit in.
	face := walk.Rectangle{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: bounds.Height}
	if b.width > 0 {
		if want := uidim.Scale(b.width, dpi); face.Width > want {
			face.X += (face.Width - want) / 2
			face.Width = want
		}
	}
	if want := uidim.Scale(btnH, dpi); face.Height > want {
		face.Y += (face.Height - want) / 2
		face.Height = want
	}
	if face.Width < 2 || face.Height < 2 {
		return nil
	}
	radius := uidim.Scale(uidim.ButtonRadius, dpi)
	rad := walk.Size{Width: radius, Height: radius}
	brush, err := walk.NewSolidColorBrush(bg)
	if err != nil {
		return err
	}
	defer brush.Dispose()
	_ = canvas.FillRoundedRectanglePixels(brush, face, rad)
	if !ghost {
		pen, err := walk.NewCosmeticPen(walk.PenSolid, border)
		if err == nil {
			_ = canvas.DrawRoundedRectanglePixels(pen, face, rad)
			pen.Dispose()
		}
	}

	if b.widget.Focused() && enabled {
		// uTube's focus ring: the accent, two pixels, just inside the edge of the control.
		ringInset := uidim.Scale(2, dpi)
		ring := walk.Rectangle{
			X:      face.X + ringInset,
			Y:      face.Y + ringInset,
			Width:  face.Width - ringInset*2,
			Height: face.Height - ringInset*2,
		}
		if ring.Width > 4 && ring.Height > 4 {
			if fill, err := walk.NewSolidColorBrush(colorFocus()); err == nil {
				if fp, err := walk.NewGeometricPen(walk.PenSolid, uidim.Scale(2, dpi), fill); err == nil {
					_ = canvas.DrawRoundedRectanglePixels(fp, ring, walk.Size{Width: radius, Height: radius})
					fp.Dispose()
				}
				fill.Dispose()
			}
		}
	}

	label := b.a.t(b.key)
	if b.text != "" {
		label = b.text
	}
	font := b.a.btnFont
	if b.style == stylePrimary && b.a.dlFont != nil {
		font = b.a.dlFont
	}
	slot := uidim.Scale(uidim.IconSlot, dpi)
	gap := uidim.Scale(uidim.IconTextGap, dpi)
	pad := uidim.Scale(uidim.ButtonInset, dpi)
	// A button with no mark spends none of its width on one: the slot and the gap it sat in pushed the
	// word off centre and left a hole where an icon was expected to be.
	if b.icon == iconNone {
		slot, gap = 0, 0
	}
	x := face.X + pad
	if b.iconOnly {
		// One mark, centred: the word lives in the tooltip.
		x = face.X + (face.Width-slot)/2
	} else {
		textW := uidim.Scale(72, dpi)
		if font != nil {
			if measured, _, mErr := canvas.MeasureTextPixels(label, font, face, walk.TextSingleLine|walk.TextCalcRect); mErr == nil {
				textW = measured.Width
			}
			if textW > face.Width-pad*2 {
				textW = face.Width - pad*2
			}
		}
		groupW := slot + gap + textW
		x = face.X + (face.Width-groupW)/2
		if x < face.X+pad {
			x = face.X + pad
		}
	}
	if b.icon != iconNone {
		iconRect := walk.Rectangle{
			X:      x,
			Y:      face.Y + (face.Height-slot)/2,
			Width:  slot,
			Height: slot,
		}
		drawIcon(canvas, iconRect, b.icon, fg)
	}
	if font != nil && !b.iconOnly {
		textRect := walk.Rectangle{
			X:      x + slot + gap,
			Y:      face.Y,
			Width:  face.Width - (x - face.X) - slot - gap - pad,
			Height: face.Height,
		}
		_ = canvas.DrawTextPixels(label, font, fg, textRect, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine|walk.TextNoPrefix)
	}
	return nil
}

func (b *styledButton) mouseDown(x, y int, button walk.MouseButton) {
	if button != walk.LeftButton || !b.enabled() {
		return
	}
	if b.widget != nil {
		_ = b.widget.SetFocus()
	}
	b.pressed = true
	if b.widget != nil {
		b.widget.Invalidate()
	}
}

// cursorInside asks Windows where the pointer is, rather than trusting the last mouse message: a
// WM_MOUSEMOVE only arrives while the pointer is over the control, so a button that was left has no
// event of its own and its hover stayed on — the pill it draws then sat there for good.
func (b *styledButton) cursorInside() bool {
	if b.widget == nil {
		return false
	}
	var point win.POINT
	if !win.GetCursorPos(&point) {
		return false
	}
	win.ScreenToClient(b.widget.Handle(), &point)
	box := b.widget.ClientBoundsPixels()
	return point.X >= 0 && point.Y >= 0 && int(point.X) < box.Width && int(point.Y) < box.Height
}

func (b *styledButton) mouseMove(_ int, _ int, _ walk.MouseButton) {
	b.syncHover()
	if b.hover && !b.watching {
		b.watching = true
		go b.watchHover()
	}
}

// syncHover sets the hover to what the pointer is really doing and repaints when it changed.
func (b *styledButton) syncHover() {
	if b.widget == nil {
		return
	}
	inside := b.cursorInside()
	if inside != b.hover {
		b.hover = inside
		b.widget.Invalidate()
	}
}

// watchHover follows the pointer out of the control. It only runs while the pointer was seen on a button
// and stops as soon as it has left: eight cheap checks a second, and only for the buttons the pointer is
// moving across.
func (b *styledButton) watchHover() {
	for {
		time.Sleep(120 * time.Millisecond)
		if b.widget == nil {
			b.watching = false
			return
		}
		if b.cursorInside() {
			continue
		}
		b.watching = false
		if b.hover {
			b.hover = false
			b.widget.Invalidate()
		}
		return
	}
}

func (b *styledButton) mouseUp(x, y int, button walk.MouseButton) {
	pressed := b.pressed
	b.pressed = false
	if b.widget != nil {
		b.widget.Invalidate()
	}
	if button != walk.LeftButton || !pressed || !b.enabled() {
		return
	}
	box := b.widget.ClientBoundsPixels()
	if x < 0 || y < 0 || x >= box.Width || y >= box.Height {
		return
	}
	if b.click != nil {
		b.click()
	}
}

func (b *styledButton) keyDown(key walk.Key) {
	if !b.enabled() {
		return
	}
	if key == walk.KeyReturn || key == walk.KeySpace {
		if b.click != nil {
			b.click()
		}
	}
}

func (b *styledButton) wire() {
	if b == nil || b.widget == nil {
		return
	}
	b.widget.FocusedChanged().Attach(func() {
		if b.widget != nil {
			b.widget.Invalidate()
		}
	})
}

func (b *styledButton) invalidate() {
	if b != nil && b.widget != nil {
		b.widget.Invalidate()
	}
}

func (a *App) paintProgressPixels(canvas *walk.Canvas, _ walk.Rectangle) error {
	if a.progress == nil {
		return nil
	}
	bounds := a.progress.ClientBoundsPixels()
	if err := fillRectPixels(canvas, bounds, colorPage()); err != nil {
		return err
	}
	dpi := a.progress.DPI()
	radN := uidim.Scale(progressH, dpi)
	rad := walk.Size{Width: radN, Height: radN}
	track, err := walk.NewSolidColorBrush(colorTrack())
	if err != nil {
		return err
	}
	defer track.Dispose()
	_ = canvas.FillRoundedRectanglePixels(track, bounds, rad)
	a.maybeLogPaint()
	fill, err := walk.NewSolidColorBrush(colorPrimary())
	if err != nil {
		return err
	}
	defer fill.Dispose()
	if a.progressDeterminate {
		if a.progressValue > 0 {
			w := 0
			if bounds.Width > 0 {
				w = bounds.Width * a.progressValue / 100
			}
			if w < 4 {
				w = 4
			}
			bar := bounds
			bar.Width = w
			_ = canvas.FillRoundedRectanglePixels(fill, bar, rad)
		}
		return nil
	}
	if !a.progressActive {
		return nil
	}
	span := bounds.Width * 28 / 100
	if span < uidim.Scale(24, dpi) {
		span = uidim.Scale(24, dpi)
	}
	if span > bounds.Width {
		span = bounds.Width
	}
	travel := bounds.Width - span
	x := bounds.X
	if travel > 0 {
		x += travel * a.progressPulse / 100
	}
	bar := walk.Rectangle{X: x, Y: bounds.Y, Width: span, Height: bounds.Height}
	_ = canvas.FillRoundedRectanglePixels(fill, bar, rad)
	return nil
}

func chromeBtn(b *styledButton, width int) CustomWidget {
	b.width = width
	return CustomWidget{
		AssignTo:            &b.widget,
		MinSize:             Size{Width: width, Height: btnH},
		MaxSize:             Size{Width: width, Height: btnH},
		Alignment:           AlignHCenterVCenter,
		Style:               uint32(win.WS_TABSTOP),
		Accessibility:       Accessibility{Role: AccRolePushbutton, Name: b.a.t(b.key), DefaultAction: "Press"},
		OnKeyDown:           b.keyDown,
		ClearsBackground:    false,
		InvalidatesOnResize: true,
		PaintMode:           PaintBuffered,
		PaintPixels:         b.paintPixels,
		OnMouseDown:         b.mouseDown,
		OnMouseMove:         b.mouseMove,
		OnMouseUp:           b.mouseUp,
	}
}

// chromeIconBtn is a title-bar action that draws its mark alone, at the square of the button height:
// the header of uTube is a row of marks, and a word beside every one of them is what looked out of place.
func chromeIconBtn(b *styledButton) CustomWidget {
	b.iconOnly = true
	widget := chromeBtn(b, btnH)
	widget.ToolTipText = b.a.t(b.key)
	return widget
}

// keepCueOnFocus asks Windows to keep the cue banner while the field has the focus.
//
// walk sets it with wParam FALSE, which hides the hint the moment the field is focused — and the link
// field is focused at startup, so the only place the window says what it wants would be blank. wParam
// TRUE is the documented way to show a cue over a focused edit.
func keepCueOnFocus(edit *walk.LineEdit, text string) {
	if edit == nil || text == "" {
		return
	}
	ptr, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	edit.SendMessage(win.EM_SETCUEBANNER, 1, uintptr(unsafe.Pointer(ptr)))
}

// brush keeps one solid brush per colour for the life of the window: the same few are asked for on every
// theme switch, and a GDI brush per switch is a leak for nothing.
func (a *App) brush(color walk.Color) walk.Brush {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.brushes == nil {
		a.brushes = map[walk.Color]*walk.SolidColorBrush{}
	}
	if brush, ok := a.brushes[color]; ok {
		return brush
	}
	brush, err := walk.NewSolidColorBrush(color)
	if err != nil {
		return nil
	}
	a.brushes[color] = brush
	return brush
}

// dwmSetWindowAttribute, DWMWA_USE_IMMERSIVE_DARK_MODE: the one call that makes Windows draw a dark
// caption bar. Attribute 20 is the value for Windows 10 2004 and later; 19 was the pre-release one.
var dwmSetWindowAttribute = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

var (
	gdiCreateSolidBrush = syscall.NewLazyDLL("gdi32.dll").NewProc("CreateSolidBrush")
	userCallWindowProc  = syscall.NewLazyDLL("user32.dll").NewProc("CallWindowProcW")
)

// brushHandle is an HBRUSH for a colour, made once per colour. A WM_CTLCOLOR* answer is the handle
// itself, so it has to live as long as the control that is painted with it.
func (a *App) brushHandle(color walk.Color) uintptr {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.hbrushes == nil {
		a.hbrushes = map[walk.Color]uintptr{}
	}
	if handle, ok := a.hbrushes[color]; ok {
		return handle
	}
	handle, _, _ := gdiCreateSolidBrush.Call(uintptr(win.COLORREF(color)))
	a.hbrushes[color] = handle
	return handle
}

// colourCombo gives a combo box its text colour back.
//
// `DarkMode_CFD` paints a combo dark, and its text then comes out black on it: the colour of that text is
// answered by the window that owns the combo, and walk answers nothing for a combo box
// (`handleWMCTLCOLOR` returns 0 for them), so the system default — black — is what it got. The combo is
// given a procedure of its own that answers those three messages and passes everything else on.
func (a *App) colourCombo(combo *walk.ComboBox) {
	if combo == nil {
		return
	}
	hwnd := combo.Handle()
	if hwnd == 0 {
		return
	}
	a.mu.Lock()
	if a.comboProcs == nil {
		a.comboProcs = map[win.HWND]uintptr{}
	}
	_, already := a.comboProcs[hwnd]
	a.mu.Unlock()
	if already {
		return
	}
	proc := syscall.NewCallback(func(h, msg, wParam, lParam uintptr) uintptr {
		switch uint32(msg) {
		case win.WM_CTLCOLORSTATIC, win.WM_CTLCOLOREDIT, win.WM_CTLCOLORLISTBOX:
			hdc := win.HDC(wParam)
			win.SetTextColor(hdc, win.COLORREF(colorText()))
			win.SetBkColor(hdc, win.COLORREF(colorField()))
			if brush := a.brushHandle(colorField()); brush != 0 {
				return brush
			}
		}
		a.mu.Lock()
		old := a.comboProcs[win.HWND(h)]
		a.mu.Unlock()
		result, _, _ := userCallWindowProc.Call(old, h, msg, wParam, lParam)
		return result
	})
	old := win.SetWindowLongPtr(hwnd, win.GWLP_WNDPROC, proc)
	if old != 0 {
		a.mu.Lock()
		// Stored after the swap, so the procedure above reads it for everything it does not answer.
		a.comboProcs[hwnd] = old
		a.mu.Unlock()
	}
}

// fitComboHeight makes the closed part of a combo as tall as the buttons beside it.
//
// The height the window is given is not the height Windows paints the selection field at: that one comes
// from the item height, and index -1 is the selection field itself.
func fitComboHeight(combo *walk.ComboBox, height int) {
	if combo == nil {
		return
	}
	hwnd := combo.Handle()
	if hwnd == 0 {
		return
	}
	dpi := combo.DPI()
	if dpi <= 0 {
		dpi = 96
	}
	// A combo's frame is 2 px top and bottom at 96 DPI.
	field := uidim.Scale(height, dpi) - uidim.Scale(4, dpi)
	win.SendMessage(hwnd, win.CB_SETITEMHEIGHT, ^uintptr(0), uintptr(field))
}

// darkCaption asks Windows for the dark title bar, so the frame of the window agrees with its inside.
func darkCaption(hwnd win.HWND, dark bool) {
	if hwnd == 0 || dwmSetWindowAttribute.Find() != nil {
		return
	}
	var value int32
	if dark {
		value = 1
	}
	// BOOL is 4 bytes; the call refuses anything else.
	_, _, _ = dwmSetWindowAttribute.Call(uintptr(hwnd), 20, uintptr(unsafe.Pointer(&value)), 4)
}

// themeFields is the dark rendering of the native fields.
//
// A LineEdit and a ComboBox are drawn by Windows, not by this app: in the dark window they came out as
// white slabs with black text, which is what "not uTube's dark" looked like. `DarkMode_CFD` is the theme
// the shell itself gives an edit or a combo in dark mode, and `nil` puts the light one back.
func (a *App) themeFields() {
	var name *uint16
	if darkUI {
		parsed, err := syscall.UTF16PtrFromString("DarkMode_CFD")
		if err != nil {
			return
		}
		name = parsed
	}
	apply := func(h win.HWND) {
		if h != 0 {
			win.SetWindowTheme(h, name, nil)
		}
	}
	if a.mw != nil {
		darkCaption(a.mw.Handle(), darkUI)
	}
	if a.urlEdit != nil {
		apply(a.urlEdit.Handle())
		a.urlEdit.SetTextColor(colorText())
		a.urlEdit.SetBackground(a.brush(colorFieldIn()))
	}
	if a.fileEdit != nil {
		apply(a.fileEdit.Handle())
		a.fileEdit.SetTextColor(colorText())
		a.fileEdit.SetBackground(a.brush(colorField()))
	}
	if a.folderCombo != nil {
		apply(a.folderCombo.Handle())
		// An editable combo paints its text in a child edit of its own.
		apply(win.GetWindow(a.folderCombo.Handle(), win.GW_CHILD))
	}
	a.colourCombo(a.folderCombo)
	fitComboHeight(a.folderCombo, btnH)
}

type clipLabel struct {
	widget   *walk.CustomWidget
	text     string
	tip      string
	color    func() walk.Color
	backdrop func() walk.Color
	path     bool
	lines    int
}

func (c *clipLabel) setText(full, tip string) {
	if c == nil {
		return
	}
	c.text = full
	c.tip = tip
	if c.widget == nil {
		return
	}
	hint := tip
	if hint == "" {
		hint = full
	}
	_ = c.widget.SetToolTipText(hint)
	c.widget.Invalidate()
}

func (c *clipLabel) paint(canvas *walk.Canvas, _ walk.Rectangle) error {
	if c == nil || c.widget == nil {
		return nil
	}
	bounds := c.widget.ClientBoundsPixels()
	bg := colorPage()
	if c.backdrop != nil {
		bg = c.backdrop()
	}
	if err := fillRectPixels(canvas, bounds, bg); err != nil {
		return err
	}
	if c.text == "" {
		return nil
	}
	fg := colorMuted()
	if c.color != nil {
		fg = c.color()
	}
	flags := walk.TextLeft | walk.TextVCenter | walk.TextSingleLine | walk.TextNoPrefix | walk.TextEndEllipsis
	if c.path {
		flags = walk.TextLeft | walk.TextVCenter | walk.TextSingleLine | walk.TextNoPrefix | walk.TextPathEllipsis
	} else if c.lines >= 2 {
		flags = walk.TextLeft | walk.TextWordbreak | walk.TextEditControl | walk.TextEndEllipsis | walk.TextNoPrefix
	}
	font := c.widget.Font()
	return canvas.DrawTextPixels(c.text, font, fg, bounds, flags)
}

func (c *clipLabel) decl(minH int) CustomWidget {
	return CustomWidget{
		AssignTo:            &c.widget,
		MinSize:             Size{Width: 80, Height: minH},
		MaxSize:             Size{Height: minH},
		AlwaysConsumeSpace:  true,
		ClearsBackground:    false,
		InvalidatesOnResize: true,
		PaintMode:           PaintBuffered,
		PaintPixels:         c.paint,
	}
}

func (a *App) paintThumb(canvas *walk.Canvas, _ walk.Rectangle) error {
	if a.thumbWidget == nil {
		return nil
	}
	bounds := a.thumbWidget.ClientBoundsPixels()
	if err := fillRectPixels(canvas, bounds, colorThumbWell()); err != nil {
		return err
	}
	if a.thumbImg == nil {
		return nil
	}
	x, y, w, h := uidim.Contain(bounds.Width, bounds.Height, a.thumbPxW, a.thumbPxH)
	if w < 1 || h < 1 {
		return nil
	}
	dest := walk.Rectangle{
		X:      bounds.X + x,
		Y:      bounds.Y + y,
		Width:  w,
		Height: h,
	}
	return canvas.DrawImageStretchedPixels(a.thumbImg, dest)
}
