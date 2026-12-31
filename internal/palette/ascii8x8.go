// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package palette

import "math/bits"

// ascii8x8Entry pairs a single printable ASCII character with its 8x8 binary
// coverage bitmap (MSB = top-left (0,0), LSB = bottom-right (7,7), row-major),
// rasterized from Consolas at 32x64 and downsampled to 8x8 at threshold 0.22.
type ascii8x8Entry struct {
	ch   byte
	bits uint64
}

var defaultASCII8x8Entries = []ascii8x8Entry{
	{' ', 0x0000000000000000},
	{'!', 0x0000181818180000},
	{'"', 0x00243c0000000000},
	{'#', 0x0000347e7e2c0000},
	{'%', 0x0072d6783e6b0400},
	{'&', 0x00186c387e6e3000},
	{'\'', 0x0008180000000000},
	{'(', 0x0004183030301804},
	{')', 0x0020180c0c0c1820},
	{'*', 0x00003c3c00000000},
	{'+', 0x000000187e180000},
	{',', 0x0000000000181820},
	{'-', 0x000000003c000000},
	{'.', 0x0000000000181000},
	{'/', 0x0000040810306000},
	{':', 0x0000001800180000},
	{';', 0x0000001800181820},
	{'<', 0x0000001c301c0000},
	{'=', 0x0000007e7e7e0000},
	{'>', 0x000000380c380000},
	{'?', 0x00101c0c18101000},
	{'@', 0x001c625ffffe403c},
	{'A', 0x0000183c667e0000},
	{'C', 0x00003e6060721c00},
	{'H', 0x000062667e620000},
	{'I', 0x00007c18183c0000},
	{'L', 0x00002020203c0000},
	{'M', 0x0000667e5a420000},
	{'N', 0x000062726e6e0000},
	{'O', 0x00007e42427e1800},
	{'U', 0x0000666666661800},
	{'V', 0x0000436634380000},
	{'W', 0x0000435a5a660000},
	{'X', 0x0000663c3c660000},
	{'Y', 0x0000663c18180000},
	{'[', 0x001c30303030301c},
	{'\\', 0x00003010080c0600},
	{']', 0x00380c0c0c0c0c38},
	{'^', 0x0000182600000000},
	{'_', 0x00000000000000ff},
	{'`', 0x0020100000000000},
	{'a', 0x0000003e3e6e3000},
	{'c', 0x0000003c60341c00},
	{'e', 0x0000007e7e701c00},
	{'h', 0x0000607e66660000},
	{'i', 0x00181838183c0000},
	{'l', 0x00381818183c0000},
	{'m', 0x0000007e5a5a0000},
	{'n', 0x0000007e66660000},
	{'o', 0x0000007e427e1800},
	{'u', 0x00000066666e1000},
	{'v', 0x0000006634180000},
	{'w', 0x000000425a7e0000},
	{'x', 0x00000076187e0000},
	{'{', 0x000c18107018180c},
	{'|', 0x0018181818181800},
	{'}', 0x003018080e181830},
	{'~', 0x000000007e000000},
}

func buildDefaultASCII8x8Set() *MosaicSet {
	syms := make([]MosaicSymbol, len(defaultASCII8x8Entries))
	for i, e := range defaultASCII8x8Entries {
		fg := bits.OnesCount64(e.bits)
		syms[i] = MosaicSymbol{
			Ch:      string(e.ch),
			Bits:    e.bits,
			FGCount: fg,
			BGCount: 64 - fg,
		}
	}
	return &MosaicSet{
		Symbols:     syms,
		NoFullBlock: true,
	}
}

// DefaultASCII8x8Set is the compiled 8x8 binary bitmap set for DefaultASCIIFitChars,
// enabling popcount-shortlisted shape matching in ascii-hd.
var DefaultASCII8x8Set = buildDefaultASCII8x8Set()
