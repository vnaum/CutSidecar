//go:build linux && !cli

package main

import (
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// startX11Tray embeds a small icon in XEmbed trays such as IceWM's taskbar.
func startX11Tray(w fyne.Window) (func(), bool) {
	c, err := xgb.NewConn()
	if err != nil {
		return nil, false
	}
	fail := func() (func(), bool) { c.Close(); return nil, false }
	atom := func(name string) (xproto.Atom, error) {
		r, e := xproto.InternAtom(c, false, uint16(len(name)), name).Reply()
		if e != nil {
			return 0, e
		}
		return r.Atom, nil
	}
	selection, err := atom(fmt.Sprintf("_NET_SYSTEM_TRAY_S%d", c.DefaultScreen))
	if err != nil {
		return fail()
	}
	owner, err := xproto.GetSelectionOwner(c, selection).Reply()
	if err != nil || owner.Owner == 0 {
		return fail()
	}
	opcode, err := atom("_NET_SYSTEM_TRAY_OPCODE")
	if err != nil {
		return fail()
	}
	embed, err := atom("_XEMBED_INFO")
	if err != nil {
		return fail()
	}
	screen := xproto.Setup(c).DefaultScreen(c)
	win, err := xproto.NewWindowId(c)
	if err != nil {
		return fail()
	}
	mask := uint32(xproto.CwBackPixel | xproto.CwEventMask)
	err = xproto.CreateWindowChecked(c, screen.RootDepth, win, screen.Root, 0, 0, 24, 24, 0, xproto.WindowClassInputOutput, screen.RootVisual, mask, []uint32{screen.WhitePixel, xproto.EventMaskExposure | xproto.EventMaskButtonPress | xproto.EventMaskStructureNotify}).Check()
	if err != nil {
		return fail()
	}
	info := make([]byte, 8)
	xgb.Put32(info, 0)
	xgb.Put32(info[4:], 1)
	if err = xproto.ChangePropertyChecked(c, xproto.PropModeReplace, win, embed, embed, 32, 2, info).Check(); err != nil {
		return fail()
	}
	if err = xproto.ChangeWindowAttributesChecked(c, owner.Owner, xproto.CwEventMask, []uint32{xproto.EventMaskStructureNotify}).Check(); err != nil {
		return fail()
	}
	gc, err := xproto.NewGcontextId(c)
	if err != nil {
		return fail()
	}
	if err = xproto.CreateGCChecked(c, gc, xproto.Drawable(win), 0, nil).Check(); err != nil {
		return fail()
	}
	event := xproto.ClientMessageEvent{Format: 32, Window: owner.Owner, Type: opcode, Data: xproto.ClientMessageDataUnionData32New([]uint32{0, 0, uint32(win), 0, 0})}
	if err = xproto.SendEventChecked(c, false, owner.Owner, xproto.EventMaskNoEvent, string(event.Bytes())).Check(); err != nil {
		return fail()
	}
	ready := make(chan bool, 1)
	go func() {
		announced := false
		for {
			event, err := c.WaitForEvent()
			if err != nil || event == nil {
				if !announced {
					ready <- false
				}
				return
			}
			switch e := event.(type) {
			case xproto.ReparentNotifyEvent:
				if e.Window == win && e.Parent != screen.Root && !announced {
					announced = true
					ready <- true
				}
			case xproto.ExposeEvent:
				xproto.ChangeGC(c, gc, xproto.GcForeground, []uint32{0x2b65ae})
				xproto.PolyFillRectangle(c, xproto.Drawable(win), gc, []xproto.Rectangle{{X: 3, Y: 7, Width: 18, Height: 11}, {X: 6, Y: 3, Width: 12, Height: 18}})
				xproto.ChangeGC(c, gc, xproto.GcForeground, []uint32{0xffffff})
				xproto.PolyFillRectangle(c, xproto.Drawable(win), gc, []xproto.Rectangle{{X: 8, Y: 4, Width: 8, Height: 3}, {X: 8, Y: 15, Width: 8, Height: 5}})
			case xproto.ButtonPressEvent:
				if e.Event == win {
					fyne.Do(func() { w.Show(); w.RequestFocus() })
				}
			case xproto.DestroyNotifyEvent:
				if e.Window == owner.Owner || e.Window == win {
					if !announced {
						ready <- false
					} else {
						fyne.Do(func() { w.SetCloseIntercept(nil); w.Show() })
					}
					return
				}
			}
		}
	}()
	select {
	case ok := <-ready:
		if !ok {
			return fail()
		}
	case <-time.After(2 * time.Second):
		return fail()
	}
	return c.Close, true
}
