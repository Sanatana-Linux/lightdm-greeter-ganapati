package ui

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// drawWallpaper paints the wallpaper image to fill the entire window using a
// cover fit (scale up/down proportionally and crop the overflow), so the full
// image is always displayed with no distortion.
func (w *Window) drawWallpaper(gtx layout.Context) {
	size := gtx.Constraints.Max

	isz := w.wallpaperOp.Size()
	iw := float32(isz.X)
	ih := float32(isz.Y)
	if iw <= 0 || ih <= 0 {
		return
	}
	sw := float32(size.X)
	sh := float32(size.Y)

	// Cover-fit scale: the larger of the two axis ratios so the image always
	// covers the window, cropping the longer dimension.
	scale := sw / iw
	if sh/ih > scale {
		scale = sh / ih
	}

	// Center the scaled image by offsetting by half the remaining space.
	dw := iw * scale
	dh := ih * scale
	off := f32.Point{
		X: (sw - dw) / 2,
		Y: (sh - dh) / 2,
	}

	// Clip to the window, then scale+offset the image so the cover-fit
	// transformation is applied and paint. The clip stack must stay pushed
	// until after painting (pushing and immediately popping would leave the
	// paint unclipped).
	clipStack := clip.Rect{Max: size}.Push(gtx.Ops)
	// Push the transform so it only affects the wallpaper ops. Using Add here
	// would leak the transform into every subsequent op of the frame — the
	// input router folds TypeTransform ops into the hit-area transform, so a
	// leaked scale/offset would break pointer and keyboard input for the
	// entire login UI.
	trans := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Point{X: scale, Y: scale}).Offset(off)).Push(gtx.Ops)
	w.wallpaperOp.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	trans.Pop()
	clipStack.Pop()
}

// drawImageCover paints img scaled to cover the given box (aspect-preserving,
// centre-cropped), respecting the currently active clip stack. It fills the
// circular avatar with a square-ish source image without distortion.
func drawImageCover(gtx layout.Context, imgOp paint.ImageOp, box image.Point) {
	isz := imgOp.Size()
	iw := float32(isz.X)
	ih := float32(isz.Y)
	if iw <= 0 || ih <= 0 || box.X <= 0 || box.Y <= 0 {
		return
	}
	sw := float32(box.X)
	sh := float32(box.Y)

	scale := sw / iw
	if sh/ih > scale {
		scale = sh / ih
	}
	dw := iw * scale
	dh := ih * scale
	off := f32.Point{X: (sw - dw) / 2, Y: (sh - dh) / 2}

	trans := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Point{X: scale, Y: scale}).Offset(off)).Push(gtx.Ops)
	imgOp.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	trans.Pop()
}

// Render draws the entire immediate-mode user interface on the given frame context
func (w *Window) Render(gtx layout.Context) layout.Dimensions {
	// Paint the wallpaper (cover-fit) when one is available, otherwise fall
	// back to the solid theme background color.
	if w.hasWallpaper {
		w.drawWallpaper(gtx)
	} else {
		paint.Fill(gtx.Ops, w.theme.Palette.Bg)
	}

	// Outer layout wrapper: center the login dialog on the monitor that
	// currently hosts it (an eDP/built-in panel by default; follows the
	// pointer onto any other attached monitor). The wallpaper behind it
	// already paints across every monitor, so non-active monitors show only
	// the background.
	return w.dialogFrame(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{
				Top:    unit.Dp(20),
				Bottom: unit.Dp(20),
				Left:   unit.Dp(40),
				Right:  unit.Dp(40),
			}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {

				// Main login box layout list (Slick Greeter vertical stack)
				return layout.Flex{
					Axis:      layout.Vertical,
					Alignment: layout.Middle,
				}.Layout(gtx,

					// 0. Slick Greeter Clock Widget at Top
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: unit.Dp(20)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							timeStr := time.Now().Format("3:04 PM — Monday, January 2")
							clockLbl := material.Body1(w.theme, timeStr)
							clockLbl.Color = w.mutedColor
							clockLbl.Alignment = text.Middle
							return clockLbl.Layout(gtx)
						})
					}),

					// 1. Main Login Box Container (Slick Greeter Frosted Card)
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return w.drawLoginPanel(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{
								Axis:      layout.Vertical,
								Alignment: layout.Middle,
							}.Layout(gtx,

								// A. User Avatar Tile (Slick Greeter Profile Icon)
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Bottom: unit.Dp(20)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										size := gtx.Dp(unit.Dp(64))
										// Rounded square rather than a circle: the
										// default icon is not a face, so a circular
										// crop would clip its artwork.
										cornerRadius := gtx.Dp(unit.Dp(12))
										box := image.Point{X: size, Y: size}

										defer clip.RRect{
											Rect: image.Rectangle{Max: box},
											NE:   cornerRadius, NW: cornerRadius, SE: cornerRadius, SW: cornerRadius,
										}.Push(gtx.Ops).Pop()

										if w.hasAvatar {
											// Default user avatar from the active icon
											// theme (or the bundled Sanatana icon),
											// cover-fit into the tile.
											drawImageCover(gtx, w.avatarOp, box)
										} else {
											paint.Fill(gtx.Ops, w.avatarColor)
										}

										return layout.Dimensions{Size: box}
									})
								}),

								// B. User Credential Input Fields
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !w.needPassword {
										// Draw Username field. Request keyboard
										// focus for the field as it is laid out: the
										// greeter runs without a window manager, so
										// nothing grants focus automatically.
										return layout.Inset{Bottom: unit.Dp(15)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											if w.focusTarget != &w.usernameEditor {
												gtx.Execute(key.FocusCmd{Tag: &w.usernameEditor})
												w.focusTarget = &w.usernameEditor
											}
											return w.drawInputField(gtx, &w.usernameEditor, "Username")
										})
									} else {
										// Draw Password prompt and field
										return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
													lbl := material.Body2(w.theme, w.promptText)
													lbl.Color = w.theme.Palette.Fg
													return lbl.Layout(gtx)
												})
											}),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return layout.Inset{Bottom: unit.Dp(15)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
													if w.focusTarget != &w.passwordEditor {
														gtx.Execute(key.FocusCmd{Tag: &w.passwordEditor})
														w.focusTarget = &w.passwordEditor
													}
													return w.drawInputField(gtx, &w.passwordEditor, "Password")
												})
											}),
										)
									}
								}),

								// C. Desktop Session Selector Dropdown (Slick Greeter style)
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Bottom: unit.Dp(20)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return w.drawSessionSelector(gtx)
									})
								}),

								// D. Control Actions (Login, Cancel buttons)
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
										layout.Flexed(0.5, func(gtx layout.Context) layout.Dimensions {
											btnText := "Sign In"
											if w.isAuthenticating && !w.needPassword {
												btnText = "Verifying..."
											}
											btn := material.Button(w.theme, &w.loginClick, btnText)
											btn.Background = w.theme.Palette.ContrastBg
											btn.Color = w.theme.Palette.ContrastFg
											return btn.Layout(gtx)
										}),
										layout.Rigid(layout.Spacer{Width: unit.Dp(15)}.Layout),
										layout.Flexed(0.5, func(gtx layout.Context) layout.Dimensions {
											btn := material.Button(w.theme, &w.cancelClick, "Reset")
											btn.Background = w.secondaryColor
											btn.Color = w.theme.Palette.Fg
											return btn.Layout(gtx)
										}),
									)
								}),
							)
						})
					}),

					// 3. Informational/Error Status Text Bar
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if w.statusMsg == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: unit.Dp(25)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							lbl := material.Body2(w.theme, w.statusMsg)
							if w.isError {
								lbl.Color = w.errorColor
							} else {
								lbl.Color = w.successColor
							}
							lbl.Alignment = text.Middle
							return lbl.Layout(gtx)
						})
					}),
				)
			})
		})
	})
}

// dialogFrame centers the login dialog on the monitor that currently hosts
// it (an eDP/built-in panel by default; follows the pointer onto any other
// attached monitor). It constrains the layout to that monitor's size and
// shifts the drawing origin to its top-left in pixel coordinates (not dp),
// so layout.Center centers within the monitor rather than across the whole
// multi-monitor window. The wallpaper already paints every monitor, so
// non-active monitors show only the background.
func (w *Window) dialogFrame(gtx layout.Context, children layout.Widget) layout.Dimensions {
	mon := w.activeMonitorRect()
	if mon.Empty() {
		return children(gtx)
	}
	// Shift origin to the monitor's top-left (pixels) and constrain layout to
	// the monitor size so the dialog is centered on that monitor.
	defer op.Offset(image.Point{mon.Min.X, mon.Min.Y}).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(mon.Size())
	return children(gtx)
}

// activeMonitorRect returns the bounding rectangle of the monitor that
// currently shows the login dialog, in root/window coordinates.
func (w *Window) activeMonitorRect() image.Rectangle {
	if len(w.monitors) == 0 || w.dialogMonitor < 0 || w.dialogMonitor >= len(w.monitors) {
		return image.Rectangle{}
	}
	m := w.monitors[w.dialogMonitor]
	return image.Rect(m.X, m.Y, m.X+m.W, m.Y+m.H)
}

// drawLoginPanel renders a padded rounded panel background in Slick Greeter
// style. The background is sized to the widget content (not the window), so
// the card wraps its fields instead of painting over the whole display.
func (w *Window) drawLoginPanel(gtx layout.Context, widget layout.Widget) layout.Dimensions {
	bgColor := w.panelColor
	// Slightly translucent surface lets the wallpaper glow through for a
	// frosted-glass effect; keep it mostly opaque so text stays readable.
	bgColor.A = 0xE6
	cornerRadius := gtx.Dp(unit.Dp(16))

	background := func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		defer clip.RRect{
			Rect: image.Rectangle{Max: size},
			NE:   cornerRadius, NW: cornerRadius, SE: cornerRadius, SW: cornerRadius,
		}.Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, bgColor)
		return layout.Dimensions{Size: size}
	}

	content := func(gtx layout.Context) layout.Dimensions {
		// Keep the card a comfortable width even on very wide displays.
		if maxW := gtx.Dp(unit.Dp(420)); gtx.Constraints.Max.X > maxW {
			gtx.Constraints.Max.X = maxW
		}
		return layout.UniformInset(unit.Dp(30)).Layout(gtx, widget)
	}

	return layout.Background{}.Layout(gtx, background, content)
}

// drawInputField renders a credential editor inside a dark, recessed input
// box: padded away from the box edges and outlined with a hairline border
// that separates it from the surrounding login card.
func (w *Window) drawInputField(gtx layout.Context, editor *widget.Editor, hint string) layout.Dimensions {
	// Keep the box a comfortable width even while both inputs are empty, so
	// the field reads as an input rather than a bare line of text.
	if minW := gtx.Dp(unit.Dp(320)); gtx.Constraints.Min.X < minW {
		gtx.Constraints.Min.X = minW
	}
	if gtx.Constraints.Max.X < gtx.Constraints.Min.X {
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
	}
	cornerRadius := gtx.Dp(unit.Dp(6))
	// Strokes are measured in device pixels, so scale 0.5dp explicitly
	// rather than letting the dp-to-pixel conversion round it to 0 or 1.
	strokeWidth := float32(unit.Dp(0.5)) * gtx.Metric.PxPerDp

	shape := func(size image.Point) clip.RRect {
		return clip.RRect{
			Rect: image.Rectangle{Max: size},
			NE:   cornerRadius, NW: cornerRadius, SE: cornerRadius, SW: cornerRadius,
		}
	}

	background := func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		rr := shape(size)
		// Fill inside its own clip, then stroke the same outline without
		// that clip so the hairline is not halved by the fill clip.
		func() {
			defer rr.Push(gtx.Ops).Pop()
			paint.Fill(gtx.Ops, w.inputColor)
		}()
		func() {
			defer clip.Stroke{Path: rr.Path(gtx.Ops), Width: strokeWidth}.Op().Push(gtx.Ops).Pop()
			paint.Fill(gtx.Ops, w.inputBorderColor)
		}()
		return layout.Dimensions{Size: size}
	}

	content := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{
			Top:    unit.Dp(8),
			Bottom: unit.Dp(8),
			Left:   unit.Dp(10),
			Right:  unit.Dp(10),
		}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			ed := material.Editor(w.theme, editor, hint)
			ed.Color = w.theme.Palette.Fg
			ed.HintColor = w.mutedColor
			return ed.Layout(gtx)
		})
	}

	return layout.Background{}.Layout(gtx, background, content)
}

// drawSessionSelector draws the current active session name and exposes a dropdown layout if toggled open
func (w *Window) drawSessionSelector(gtx layout.Context) layout.Dimensions {
	activeSessName := "No Sessions Found"
	if w.currentSess < len(w.sessions) {
		activeSessName = fmt.Sprintf("Session: %s (%s)", w.sessions[w.currentSess].Name, w.sessions[w.currentSess].Type)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			btn := material.Button(w.theme, &w.sessMenuClick, activeSessName)
			btn.Background = w.secondaryColor
			btn.Color = w.theme.Palette.Fg
			return btn.Layout(gtx)
		}),
		// Keyboard hint: the dropdown is mouse-driven, so advertise the F1
		// cycle key (handled in handleActions) whenever there is more than one
		// session to pick from. Without it the selector is undiscoverable with
		// no pointer attached.
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(w.sessions) < 2 {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				hint := material.Caption(w.theme, "F1 to change session (Shift+F1 to go back)")
				hint.Color = w.mutedColor
				hint.Alignment = text.Middle
				return hint.Layout(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !w.showSessions {
				return layout.Dimensions{}
			}
			// Draw dropdown options list below
			return layout.Inset{Top: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return w.drawDropdownMenu(gtx)
			})
		}),
	)
}

// drawDropdownMenu renders session choices inside an absolute stacked box overlay
func (w *Window) drawDropdownMenu(gtx layout.Context) layout.Dimensions {
	bgColor := w.secondaryColor
	bgColor.A = 0xF2
	cornerRadius := gtx.Dp(unit.Dp(6))

	background := func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		defer clip.RRect{
			Rect: image.Rectangle{Max: size},
			NE:   cornerRadius, NW: cornerRadius, SE: cornerRadius, SW: cornerRadius,
		}.Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, bgColor)
		return layout.Dimensions{Size: size}
	}

	// Lay options vertically
	content := func(gtx layout.Context) layout.Dimensions {
		flexItems := make([]layout.FlexChild, len(w.sessions))
		for i := range w.sessions {
			idx := i
			flexItems[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				btn := material.Button(w.theme, &w.sessionClicks[idx], w.sessions[idx].Name)
				if idx == w.currentSess {
					btn.Background = w.theme.Palette.ContrastBg
					btn.Color = w.theme.Palette.ContrastFg
				} else {
					btn.Background = color.NRGBA{}
					btn.Color = w.theme.Palette.Fg
				}
				return btn.Layout(gtx)
			})
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, flexItems...)
	}

	return layout.Background{}.Layout(gtx, background, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(5)).Layout(gtx, content)
	})
}
