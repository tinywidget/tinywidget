package dsi

// DW-GDMA settings for streaming a frame from memory into the DSI bridge.
// The DW-GDMA is a DesignWare AXI DMA controller. IDF's esp_lcd_panel_dpi.c
// sets it up through dw_gdma.c; the values here reproduce the registers that
// IDF left on the board (see dma_test.go).
//
// One link-list item (LLI) describes the whole frame: read 64-bit words from
// the framebuffer, write them all to the bridge's FIFO address, which stays
// fixed. At the end of the frame the channel stops and raises "transfer
// done"; the interrupt handler marks the item valid again and restarts it.

// bridgeFIFO is MIPI_DSI_BRG_MEM_BASE, where the DMA writes pixel words.
const bridgeFIFO = 0x50105000

const (
	masterDSI = 0 // AXI port 0 reaches the DSI bridge
	masterMem = 1 // AXI port 1 reaches SRAM and PSRAM

	width64 = 3 // transfer width code for 64 bits

	burstIncr  = 0 // source address counts up
	burstFixed = 1 // destination stays at the FIFO address

	msize256 = 7 // burst of 256 items
	msize512 = 8 // burst of 512 items

	burstLen = 16 // AXI burst length; ARLEN/AWLEN hold it minus one

	multiblkList = 3 // block parameters come from link-list items

	flowM2PDMA = 1 // memory to peripheral, DMA decides when it is done

	lliLast = 1 << 30 // the channel stops after this item

	llpMasterMem = 1 // the LLP's low bit: fetch the item over the memory port
)

// dmaCtlLo is the item's control word, low half (CTL0): which AXI port
// each side uses, address mode, transfer width and burst size. IDF reads
// with 512-item bursts and writes the FIFO in 256-item bursts.
func dmaCtlLo() uint32 {
	return masterMem<<0 | masterDSI<<2 |
		burstIncr<<4 | burstFixed<<6 |
		width64<<8 | width64<<11 |
		msize512<<14 | msize256<<18
}

// dmaCtlHi is the control word's high half (CTL1): AXI burst lengths, plus
// the "last item" and "valid" markers. The hardware clears valid when it
// has used the item, which is why the handler sets it again every frame.
func dmaCtlHi(valid bool) uint32 {
	v := uint32(1<<6|(burstLen-1)<<7) | // ARLEN_EN, ARLEN
		uint32(1<<15|(burstLen-1)<<16) | // AWLEN_EN, AWLEN
		lliLast // it is the only one, except in Hold
	if valid {
		v |= 1 << 31
	}
	return v
}

// dmaCfgLo is the channel's CFG0: both sides take their block settings from
// the link list.
func dmaCfgLo() uint32 { return multiblkList<<0 | multiblkList<<2 }

// dmaCfgHi is the channel's CFG1: memory-to-peripheral with the DMA as flow
// controller, hardware handshakes on both sides (peripheral 0 is the DSI
// bridge), priority 1, and at most 5 reads and 2 writes outstanding (the
// fields hold the counts minus one).
func dmaCfgHi() uint32 {
	const priority, srcOutstanding, dstOutstanding = 1, 5, 2
	return flowM2PDMA<<0 |
		0<<3 | 0<<4 | // hardware handshake for source and destination
		0<<7 | 0<<12 | // handshake peripheral: DSI
		priority<<17 |
		(srcOutstanding-1)<<23 | (dstOutstanding-1)<<27
}

// frameWords is the frame size in 64-bit DMA words, the unit of the item's
// BLOCK_TS and the bridge's RAW_NUM_TOTAL.
func frameWords(t Timing, bitsPerPixel uint32) uint32 {
	return t.HActive * t.VActive * bitsPerPixel / 64
}
