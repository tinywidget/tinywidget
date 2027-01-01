// Package meter tells where the time of a frame goes. The toolkit calls Enter
// and Leave around its work. They do nothing, and cost nothing, unless the
// program is built with -tags meter, for a board with a RISC-V processor.
//
//	meter.Reset()
//	// draw some frames
//	for k := range meter.Kinds {
//		println(meter.Name(k), meter.Cycles(k))
//	}
package meter

// Kind is a kind of work.
type Kind int

const (
	Rest     Kind = iota // events, movement, layout, and what isn't below
	Fill                 // areas in one colour, also with round corners
	Gradient             // also Fade
	Cutout
	Picture // pixel for pixel
	Scaled  // pictures at another size
	Text    // also icons
	Copy    // from layers to the screen
	Load    // of pictures from flash
	Flush   // from the caches to memory
	Wait    // for the display
	Kinds
)

// Name is a short word for k.
func Name(k Kind) string {
	return [Kinds]string{"rest", "fill", "gradient", "cutout", "picture", "scaled", "text", "copy", "load", "flush", "wait"}[k]
}
