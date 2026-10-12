/*
 *   Copyright (c) 2026 forgezero-cli
 *
 *   This program is free software: you can redistribute it and/or modify
 *   it under the terms of the GNU General Public License as published by
 *   the Free Software Foundation, either version 3 of the License, or
 *   (at your option) any later version.
 *
 *   This program is distributed in the hope that it will be useful,
 *   but WITHOUT ANY WARRANTY; without even the implied warranty of
 *   MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 *   GNU General Public License for more details.
 *
 *   You should have received a copy of the GNU General Public License
 *   along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package gloria

var abiArgRegs = []int{7, 6, 2, 1, 8, 9}

const (
	regRAX = 0
	regRCX = 1
	regRDX = 2
	regRBX = 3
	regRSP = 4
	regRBP = 5
	regRSI = 6
	regRDI = 7
	regR8  = 8
	regR9  = 9
	regR10 = 10
	regR11 = 11
	regR12 = 12
	regR13 = 13
	regR14 = 14
	regR15 = 15
)

func appendRexW(out []byte, reg, rm int) []byte {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 0x04
	}
	if rm >= 8 {
		rex |= 0x01
	}
	return append(out, rex)
}

func emitMovRegToStack(out []byte, srcReg int, offset int) []byte {
	out = appendRexW(out, srcReg, 5)
	modrm := byte(0x80 | ((srcReg & 7) << 3) | 5)
	out = append(out, 0x89, modrm)
	disp := int32(offset)
	out = append(out, byte(disp), byte(disp>>8), byte(disp>>16), byte(disp>>24))
	return out
}

func emitMovStackToReg(out []byte, dstReg int, offset int) []byte {
	out = appendRexW(out, dstReg, 5)
	modrm := byte(0x80 | ((dstReg & 7) << 3) | 5)
	out = append(out, 0x8B, modrm)
	disp := int32(offset)
	out = append(out, byte(disp), byte(disp>>8), byte(disp>>16), byte(disp>>24))
	return out
}

func emitMovXmmToStack(out []byte, xmmReg, offset int) []byte {
	out = append(out, 0xF3)
	if xmmReg >= 8 {
		out = append(out, 0x44)
	}
	out = append(out, 0x0F, 0x11, 0x85|byte((xmmReg&7)<<3))
	return appendInt32(out, int32(offset))
}

func emitMovStackToXmm(out []byte, xmmReg, offset int) []byte {
	out = append(out, 0xF3)
	if xmmReg >= 8 {
		out = append(out, 0x44)
	}
	out = append(out, 0x0F, 0x10, 0x85|byte((xmmReg&7)<<3))
	return appendInt32(out, int32(offset))
}

func emitZeroStackRange(out []byte, offset, size int) []byte {
	out = emitMovImm64ToReg(out, regRAX, 0)
	for index := 0; index < size; index++ {
		out = emitMovByteRegToStack(out, regRAX, offset+index)
	}
	return out
}

func emitCopyStackRange(out []byte, destination, source, size int) []byte {
	for index := 0; index < size; index++ {
		out = emitMovzxByteStackToReg(out, regRAX, source+index)
		out = emitMovByteRegToStack(out, regRAX, destination+index)
	}
	return out
}

func emitLeaRbpOffset(out []byte, destination, offset int) []byte {
	out = appendRexW(out, destination, regRBP)
	out = append(out, 0x8D, 0x85|byte((destination&7)<<3))
	return appendInt32(out, int32(offset))
}

func emitMovByteRspToStack(out []byte, srcReg, offset int) []byte {
	out = appendRexByte(out, srcReg, regRSP)
	out = append(out, 0x88, 0x84|byte((srcReg&7)<<3), 0x24)
	return appendInt32(out, int32(offset))
}

func emitMovRspToReg(out []byte, dstReg, offset int) []byte {
	out = appendRexW(out, dstReg, regRSP)
	out = append(out, 0x8B, 0x84|byte((dstReg&7)<<3), 0x24)
	return appendInt32(out, int32(offset))
}

func emitMovRegToRsp(out []byte, srcReg, offset int) []byte {
	out = appendRexW(out, srcReg, regRSP)
	out = append(out, 0x89, 0x84|byte((srcReg&7)<<3), 0x24)
	return appendInt32(out, int32(offset))
}

func emitMovzxByteRspToReg(out []byte, dstReg, offset int) []byte {
	out = appendRexW(out, dstReg, regRSP)
	out = append(out, 0x0F, 0xB6, 0x84|byte((dstReg&7)<<3), 0x24)
	return appendInt32(out, int32(offset))
}

func emitMovByteRegToRsp(out []byte, srcReg, offset int) []byte {
	out = appendRexByte(out, srcReg, regRSP)
	out = append(out, 0x88, 0x84|byte((srcReg&7)<<3), 0x24)
	return appendInt32(out, int32(offset))
}

func emitMovByteBaseToStack(out []byte, srcReg, baseReg, offset int) []byte {
	out = appendRexByte(out, srcReg, baseReg)
	out = append(out, 0x88, 0x80|byte((srcReg&7)<<3)|byte(baseReg&7))
	return appendInt32(out, int32(offset))
}

func emitCopyStackToRspRange(out []byte, destination, source, size int) []byte {
	for index := 0; index < size; index++ {
		out = emitMovzxByteStackToReg(out, regRAX, source+index)
		out = emitMovByteRspToStack(out, regRAX, destination+index)
	}
	return out
}

func emitCopyStackToBaseRange(out []byte, baseReg, destination, source, size int) []byte {
	for index := 0; index < size; index++ {
		out = emitMovzxByteStackToReg(out, regRAX, source+index)
		out = emitMovByteBaseToStack(out, regRAX, baseReg, destination+index)
	}
	return out
}

func emitSubRsp(out []byte, size int) []byte {
	out = append(out, 0x48, 0x81, 0xEC)
	return appendInt32(out, int32(size))
}

func emitAddRsp(out []byte, size int) []byte {
	out = append(out, 0x48, 0x81, 0xC4)
	return appendInt32(out, int32(size))
}

func emitMovByteRegToStack(out []byte, srcReg int, offset int) []byte {
	out = appendRexByte(out, srcReg, 5)
	out = append(out, 0x88, 0x80|byte((srcReg&7)<<3)|5)
	disp := int32(offset)
	return appendInt32(out, disp)
}

func emitMovzxByteStackToReg(out []byte, dstReg int, offset int) []byte {
	out = appendRexW(out, dstReg, 5)
	out = append(out, 0x0F, 0xB6, 0x80|byte((dstReg&7)<<3)|5)
	disp := int32(offset)
	return appendInt32(out, disp)
}

func emitMovzxByteRegToReg(out []byte, srcReg, dstReg int) []byte {
	out = appendRexW(out, dstReg, srcReg)
	return append(out, 0x0F, 0xB6, 0xC0|byte((dstReg&7)<<3)|byte(srcReg&7))
}

func appendRexByte(out []byte, reg, rm int) []byte {
	rex := byte(0x40)
	if reg >= 8 {
		rex |= 0x04
	}
	if rm >= 8 {
		rex |= 0x01
	}
	if reg >= 4 || rm >= 8 {
		out = append(out, rex)
	}
	return out
}

func emitCmpRegToReg(out []byte, src, dst int) []byte {
	out = appendRexW(out, src, dst)
	modrm := byte(0xC0 | ((src & 7) << 3) | (dst & 7))
	return append(out, 0x39, modrm)
}

func emitCondJmp(out []byte, op byte) (int, []byte) {
	out = append(out, op, 0x00)
	return len(out) - 1, out
}

func emitMovImm64ToReg(out []byte, reg int, v uint64) []byte {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 0x01
	}
	out = append(out, rex, 0xB8+byte(reg&7))
	out = append(
		out,
		byte(v),
		byte(v>>8),
		byte(v>>16),
		byte(v>>24),
		byte(v>>32),
		byte(v>>40),
		byte(v>>48),
		byte(v>>56),
	)
	return out
}

func emitMovImm16ToReg(out []byte, reg int, v uint16) []byte {
	out = append(out, 0x66, 0xB8+byte(reg))
	out = append(out, byte(v), byte(v>>8))
	return out
}

func emitMovImm8ToReg(out []byte, reg int, v byte) []byte {
	if reg >= 4 {
		rex := byte(0x40)
		if reg >= 8 {
			rex |= 0x01
		}
		out = append(out, rex)
	}
	out = append(out, 0xB0+byte(reg&7), v)
	return out
}

func parseStringLiteral(str string) []byte {
	var outBytes []byte
	for i := 0; i < len(str); i++ {
		if str[i] == '\\' && i+1 < len(str) {
			switch str[i+1] {
			case 'n':
				outBytes = append(outBytes, 10)
				i++
				continue
			case 't':
				outBytes = append(outBytes, 9)
				i++
				continue
			}
		}
		outBytes = append(outBytes, str[i])
	}
	return outBytes
}

func emitMovRegToReg(out []byte, src, dst int) []byte {
	out = appendRexW(out, src, dst)
	modrm := byte(0xC0 | ((src & 7) << 3) | (dst & 7))
	return append(out, 0x89, modrm)
}

func emitAddRegToReg(out []byte, src, dst int) []byte {
	out = appendRexW(out, src, dst)
	modrm := byte(0xC0 | ((src & 7) << 3) | (dst & 7))
	return append(out, 0x01, modrm)
}

func emitSubRegToReg(out []byte, src, dst int) []byte {
	out = appendRexW(out, src, dst)
	modrm := byte(0xC0 | ((src & 7) << 3) | (dst & 7))
	return append(out, 0x29, modrm)
}

func emitAddReg8ToReg8(out []byte, src, dst int) []byte {
	out = appendRexByte(out, src, dst)
	return append(out, 0x00, 0xC0|byte((src&7)<<3)|byte(dst&7))
}

func emitSubReg8ToReg8(out []byte, src, dst int) []byte {
	out = appendRexByte(out, src, dst)
	return append(out, 0x28, 0xC0|byte((src&7)<<3)|byte(dst&7))
}

func emitAddImm8ToReg(out []byte, reg int, value byte) []byte {
	out = appendRexByte(out, 0, reg)
	return append(out, 0x80, 0xC0|byte(reg&7), value)
}

func emitSubImm8ToReg(out []byte, reg int, value byte) []byte {
	out = appendRexByte(out, 0, reg)
	return append(out, 0x80, 0xE8|byte(reg&7), value)
}

func emitAddImm64ToReg(out []byte, reg int, v uint64) []byte {
	out = appendRexW(out, 0, reg)
	out = append(out, 0x81, byte(0xC0|(reg&7)))
	out = append(out, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
	return out
}

func emitSubImm64ToReg(out []byte, reg int, v uint64) []byte {
	out = appendRexW(out, 0, reg)
	out = append(out, 0x81, byte(0xE8|(reg&7)))
	out = append(out, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
	return out
}

func emitBareMetalPrint(out []byte, str string) []byte {
	strBytes := parseStringLiteral(str)
	headerStart := len(out)
	loopStart := headerStart + 27
	out = appendBareMetalPrintHeader(out, uint64(len(strBytes)), 25)
	out = append(
		out,
		0x89, 0x02,
		0x48, 0x83, 0xC2, 0x02,
		0x48, 0xFF, 0xC6,
		0x48, 0xFF, 0xC9,
		0x0F, 0x85, 0, 0, 0, 0,
	)
	jnzDispPos := len(out) - 4
	jmpDisp := int32(loopStart - (jnzDispPos + 4))
	out[jnzDispPos] = byte(jmpDisp)
	out[jnzDispPos+1] = byte(jmpDisp >> 8)
	out[jnzDispPos+2] = byte(jmpDisp >> 16)
	out[jnzDispPos+3] = byte(jmpDisp >> 24)
	out = append(out, 0xEB, byte(len(strBytes)))
	out = append(out, strBytes...)
	return out
}

func emitLowLevelPrint(out []byte, str string, kernelMode bool) []byte {
	var strBytes []byte
	for i := 0; i < len(str); i++ {
		if str[i] == '\\' && i+1 < len(str) {
			if str[i+1] == 'n' {
				strBytes = append(strBytes, 10)
				i++
				continue
			} else if str[i+1] == 't' {
				strBytes = append(strBytes, 9)
				i++
				continue
			}
		}
		strBytes = append(strBytes, str[i])
	}
	strLen := len(strBytes)

	out = append(out, 0xEB, byte(strLen))
	out = append(out, strBytes...)

	if kernelMode {
		disp := int32(-(strLen + 7))
		out = append(out, 0x48, 0x8D, 0x3D, byte(disp), byte(disp>>8), byte(disp>>16), byte(disp>>24))
		out = append(out, 0xE8, 0x00, 0x00, 0x00, 0x00)
	} else {
		disp := int32(-(strLen + 7))
		out = append(out, 0x48, 0x8D, 0x35, byte(disp), byte(disp>>8), byte(disp>>16), byte(disp>>24))
		out = append(out, 0x50)
		out = append(out, 0x57)
		out = append(out, 0x52)
		out = append(out, 0x56)

		out = append(out, 0x48, 0xC7, 0xC7, 0x01, 0x00, 0x00, 0x00)
		out = append(out, 0x48, 0xC7, 0xC2, byte(strLen), byte(strLen>>8), byte(strLen>>16), byte(strLen>>24))
		out = append(out, 0x48, 0xC7, 0xC0, 0x01, 0x00, 0x00, 0x00)
		out = append(out, 0x0F, 0x05)

		out = append(out, 0x5E)
		out = append(out, 0x5A)
		out = append(out, 0x5F)
		out = append(out, 0x58)

	}
	return out
}

func peephole(ins []byte) []byte {
	optimized, _ := peepholeWithOffsets(ins)
	return optimized
}

func peepholeWithOffsets(ins []byte) ([]byte, []int) {
	offsets := make([]int, len(ins)+1)
	if hasRelativeBranches(ins) {
		for index := range offsets {
			offsets[index] = index
		}
		return ins, offsets
	}
	out := make([]byte, 0, len(ins))
	i := 0
	for i < len(ins) {
		removed := 0
		if i+4 <= len(ins) && ins[i] == 0x41 && ins[i+1] >= 0x50 && ins[i+1] <= 0x57 && ins[i+2] == 0x41 && ins[i+3] >= 0x58 && ins[i+3] <= 0x5F && ins[i+1]-0x50 == ins[i+3]-0x58 {
			removed = 4
		} else if i+2 <= len(ins) && ins[i] >= 0x50 && ins[i] <= 0x57 && ins[i+1] >= 0x58 && ins[i+1] <= 0x5F && ins[i]-0x50 == ins[i+1]-0x58 {
			removed = 2
		} else if i+7 <= len(ins) && ins[i]&0xF8 == 0x48 && ins[i+1] == 0x81 && ins[i+2]&0xF8 == 0xC0 && ins[i+3] == 0 && ins[i+4] == 0 && ins[i+5] == 0 && ins[i+6] == 0 {
			removed = 7
		}
		if removed != 0 {
			for index := i; index < i+removed; index++ {
				offsets[index] = len(out)
			}
			i += removed
			continue
		}
		if i+3 <= len(ins) && ins[i] == 0x48 && ins[i+1] == 0x89 {
			mod := ins[i+2]
			src := (mod >> 3) & 7
			dst := mod & 7
			if src == dst {
				for index := i; index < i+3; index++ {
					offsets[index] = len(out)
				}
				i += 3
				continue
			}
		}
		offsets[i] = len(out)
		out = append(out, ins[i])
		i++
	}
	offsets[len(ins)] = len(out)
	return out, offsets
}

func hasRelativeBranches(ins []byte) bool {
	for index := 0; index < len(ins); index++ {
		instruction := ins[index]
		if instruction == 0xE8 || instruction == 0xE9 || instruction == 0xEB || instruction >= 0x70 && instruction <= 0x7F {
			return true
		}
		if instruction == 0x0F && index+1 < len(ins) && ins[index+1] >= 0x80 && ins[index+1] <= 0x8F {
			return true
		}
	}
	return false
}

func emitPushReg(out []byte, reg int) []byte {
	if reg >= 8 {
		out = append(out, 0x41)
		out = append(out, 0x50+byte(reg-8))
	} else {
		out = append(out, 0x50+byte(reg))
	}
	return out
}

func emitPopReg(out []byte, reg int) []byte {
	if reg >= 8 {
		out = append(out, 0x41)
		out = append(out, 0x58+byte(reg-8))
	} else {
		out = append(out, 0x58+byte(reg))
	}
	return out
}

func emitNumberPrint(out []byte, numLit string) ([]byte, error) {
	var num int64
	i := 0
	for i < len(numLit) && numLit[i] >= '0' && numLit[i] <= '9' {
		num = num*10 + int64(numLit[i]-'0')
		i++
	}

	if num == 0 {
		out = append(out, 0x6A, '0')
		out = append(out, 0x48, 0xC7, 0xC0, 0x01, 0x00, 0x00, 0x00)
		out = append(out, 0x48, 0xC7, 0xC7, 0x01, 0x00, 0x00, 0x00)
		out = append(out, 0x48, 0x8D, 0x74, 0x24, 0x00)
		out = append(out, 0x48, 0xC7, 0xC2, 0x01, 0x00, 0x00, 0x00)
		out = append(out, 0x0F, 0x05)
		out = append(out, 0x48, 0x83, 0xC4, 0x08)
		return out, nil
	}

	var digits [20]byte
	n := num
	idx := 20
	for n > 0 {
		idx--
		digits[idx] = byte('0' + n%10)
		n /= 10
	}

	for j := idx; j < 20; j++ {
		out = append(out, 0x6A, digits[j])
		out = append(out, 0x48, 0xC7, 0xC0, 0x01, 0x00, 0x00, 0x00)
		out = append(out, 0x48, 0xC7, 0xC7, 0x01, 0x00, 0x00, 0x00)
		out = append(out, 0x48, 0x8D, 0x74, 0x24, 0x00)
		out = append(out, 0x48, 0xC7, 0xC2, 0x01, 0x00, 0x00, 0x00)
		out = append(out, 0x0F, 0x05)
		out = append(out, 0x48, 0x83, 0xC4, 0x08)
	}
	return out, nil
}

func emitRegisterPrint(out []byte, regName string) ([]byte, error) {
	regMap := map[string]int{
		"rax": 0, "rcx": 1, "rdx": 2, "rbx": 3,
		"rsi": 6, "rdi": 7, "r8": 8, "r9": 9,
		"r10": 10, "r11": 11, "r12": 12, "r13": 13, "r14": 14, "r15": 15,
	}
	regIdx, ok := regMap[regName]
	if !ok {
		return out, nil
	}

	out = emitPushReg(out, regRAX)
	out = emitPushReg(out, regRCX)
	out = emitPushReg(out, regRDX)

	if regIdx != regRAX {
		if regIdx <= 7 {
			out = emitMovRegToReg(out, regIdx, regRAX)
		} else {
			out = append(out, 0x49, 0x89, 0xC0+byte(regIdx-8))
		}
	}

	out = emitSyscallPrintReg(out)

	out = emitPopReg(out, regRDX)
	out = emitPopReg(out, regRCX)
	out = emitPopReg(out, regRAX)

	return out, nil
}

func emitSyscallPrintReg(out []byte) []byte {
	out = append(out, 0x50)
	out = append(out, 0x48, 0xC7, 0xC0, 0x01, 0x00, 0x00, 0x00)
	out = append(out, 0x48, 0xC7, 0xC7, 0x01, 0x00, 0x00, 0x00)
	out = emitPopReg(out, regRSI)
	out = append(out, 0x48, 0xC7, 0xC2, 0x01, 0x00, 0x00, 0x00)
	out = append(out, 0x0F, 0x05)
	return out
}
