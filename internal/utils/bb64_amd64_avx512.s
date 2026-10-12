//go:build amd64

/*
 * Copyright (c) 2026 forgezero-cli
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

#include "textflag.h"

DATA ·bb64MulVector512+0(SB)/8, $0x7f4a7c15
DATA ·bb64MulVector512+8(SB)/8, $0x7f4a7c15
DATA ·bb64MulVector512+16(SB)/8, $0x7f4a7c15
DATA ·bb64MulVector512+24(SB)/8, $0x7f4a7c15
DATA ·bb64MulVector512+32(SB)/8, $0x7f4a7c15
DATA ·bb64MulVector512+40(SB)/8, $0x7f4a7c15
DATA ·bb64MulVector512+48(SB)/8, $0x7f4a7c15
DATA ·bb64MulVector512+56(SB)/8, $0x7f4a7c15
GLOBL ·bb64MulVector512(SB), RODATA|NOPTR, $64
DATA ·bb64Low32Mask512+0(SB)/8, $0x00000000ffffffff
DATA ·bb64Low32Mask512+8(SB)/8, $0x00000000ffffffff
DATA ·bb64Low32Mask512+16(SB)/8, $0x00000000ffffffff
DATA ·bb64Low32Mask512+24(SB)/8, $0x00000000ffffffff
DATA ·bb64Low32Mask512+32(SB)/8, $0x00000000ffffffff
DATA ·bb64Low32Mask512+40(SB)/8, $0x00000000ffffffff
DATA ·bb64Low32Mask512+48(SB)/8, $0x00000000ffffffff
DATA ·bb64Low32Mask512+56(SB)/8, $0x00000000ffffffff
GLOBL ·bb64Low32Mask512(SB), RODATA|NOPTR, $64

TEXT ·HashBB64AsmAVX512(SB), NOSPLIT, $64-40
	MOVQ data+0(FP), SI
	MOVQ data_len+8(FP), CX
	MOVQ seed+24(FP), R8
	MOVQ $0x9e3779b97f4a7c15, R11
	MOVQ CX, DX
	SHRQ $6, DX
	JZ bb64v512_tail
	MOVQ R8, AX
	VMOVQ AX, X0
	VPBROADCASTQ X0, Z0
	VPXORQ Z0, Z0, Z0
	VPXORQ Z0, Z0, Z7
	VMOVDQU64 ·bb64MulVector512(SB), Z5
	VMOVDQU64 ·bb64Low32Mask512(SB), Z6
bb64v512_loop:
	VMOVDQU64 (SI), Z1
	VPXORQ Z0, Z1, Z1
	VPSRLQ $29, Z1, Z2
	VPSLLQ $35, Z1, Z3
	VPXORQ Z2, Z1, Z1
	VPXORQ Z3, Z1, Z1
	VPANDQ Z6, Z1, Z8
	VPMULUDQ Z5, Z8, Z9
	VPXORQ Z9, Z1, Z1
	VPXORQ Z1, Z7, Z7
	ADDQ $64, SI
	DECQ DX
	JNZ bb64v512_loop
	MOVQ SP, BX
	SUBQ $64, SP
	VMOVDQU64 Z7, 0(SP)
	MOVQ 0(SP), AX
	MOVQ 8(SP), BX
	XORQ BX, AX
	MOVQ 16(SP), BX
	XORQ BX, AX
	MOVQ 24(SP), BX
	XORQ BX, AX
	MOVQ 32(SP), BX
	XORQ BX, AX
	MOVQ 40(SP), BX
	XORQ BX, AX
	MOVQ 48(SP), BX
	XORQ BX, AX
	MOVQ 56(SP), BX
	XORQ BX, AX
	ADDQ $64, SP
	JMP bb64v512_finalize
bb64v512_tail:
	MOVQ R8, R9
	MOVQ CX, DX
	TESTQ CX, CX
	JZ bb64v512_finalize
bb64v512_tail_loop:
	MOVBQZX (SI), AX
	XORQ AX, R9
	ROLQ $13, R9
	IMULQ R11, R9
	INCQ SI
	DECQ DX
	JNZ bb64v512_tail_loop
	JMP bb64v512_finalize
bb64v512_finalize:
	MOVQ R8, R9
	MOVQ CX, DX
	ANDQ $63, DX
	JZ bb64v512_fold
	MOVQ SI, R10
	MOVQ data+0(FP), R12
	SUBQ R12, R10
	MOVQ R10, R13
	MOVQ CX, DX
	ANDQ $63, DX
	JMP bb64v512_done
bb64v512_fold:
	MOVQ R8, R9
	MOVQ R9, AX
	SHRQ $33, AX
	XORQ AX, R9
	IMULQ R11, R9
	MOVQ R9, AX
	SHRQ $29, AX
	XORQ AX, R9
	MOVQ R9, ret+32(FP)
	RET
bb64v512_done:
	MOVQ R9, ret+32(FP)
	RET
