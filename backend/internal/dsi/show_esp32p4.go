//go:build esp32p4

package dsi

import (
	"device/riscv"
	"runtime"
	"runtime/volatile"
	"unsafe"
)

// Show switches the display to another framebuffer, starting with the next
// frame, and returns once that frame has begun. After that the previous
// framebuffer is free to draw in. Drawing only in the framebuffer that is not
// shown keeps half-drawn frames off the screen.
//
// Call it after Start. Like NewVideo's framebuffer, fb must be exactly one
// frame, 8-byte aligned, and written back from the CPU caches.
func (v *Video) Show(fb []uint16) error {
	if err := v.Queue(fb); err != nil {
		return err
	}
	WaitFrame()
	return nil
}

// Queue is Show without the waiting. The previous framebuffer is free once
// Frames has gone up.
func (v *Video) Queue(fb []uint16) error {
	if len(fb) != len(v.fb) {
		return ErrFrameSize
	}
	addr := uintptr(unsafe.Pointer(&fb[0]))
	if addr&7 != 0 {
		return ErrFrameAlign
	}
	// The DMA reads its item again whenever armDMA starts a frame, so the
	// new source address (word 0) takes effect there.
	(*volatile.Register32)(unsafe.Pointer(lliAddr + sramUncached)).Set(uint32(addr))
	riscv.Asm("fence")
	v.fb = fb
	return nil
}

// Frames counts the frames that the display has begun.
func Frames() uint32 { return volatile.LoadUint32(&framesDone) }

// WaitFrame waits until the display starts its next frame. Other goroutines
// run meanwhile: TinyGo only switches when the running one lets it.
func WaitFrame() {
	for n := volatile.LoadUint32(&framesDone); volatile.LoadUint32(&framesDone) == n; {
		runtime.Gosched()
	}
}
