package main

// Worker waits while UI stays responsive. Closing the menu cancels without writing.
type variantPrompt struct {
	variants []packageVariant
	answer   chan int
}

var variantPrompts = make(chan variantPrompt, 1)
var variantAnswer chan int

func chooseVariant(vs []packageVariant) int {
	a := make(chan int, 1)
	variantPrompts <- variantPrompt{vs, a}
	call(user, "PostMessageW", win, 0x8008, 0, 0)
	return <-a
}
func receiveVariantPrompt() {
	p := <-variantPrompts
	opts := make([]menuOption, 0, len(p.variants))
	for i, v := range p.variants {
		idx := i
		detail := "Install this version only"
		if v.Unavailable != "" {
			detail = v.Unavailable
		}
		opts = append(opts, menuOption{v.Label, detail, v.Unavailable == "", func() { finishVariant(idx) }})
	}
	showMenu("Choose mod version", opts)
	variantAnswer = p.answer
	redraw()
}
func finishVariant(i int) {
	a := variantAnswer
	variantAnswer = nil
	closeMenu()
	if a != nil {
		a <- i
	}
}
