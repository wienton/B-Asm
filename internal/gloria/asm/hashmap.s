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
* MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
* GNU General Public License for more details.
*
* You should have received a copy of the GNU General Public License
* along with this program. If not, see <https://www.gnu.org/licenses/>.
 */


//go:build amd64

#include "textflag.h"

TEXT ·hashBytes(SB), NOSPLIT, $0-24
	MOVQ data+0(FP), SI
	MOVQ length+8(FP), CX
	MOVQ $0xcbf29ce484222325, AX
	MOVQ $0x100000001b3, R8
hash_loop:
	TESTQ CX, CX
	JE hash_done
	MOVBLZX (SI), DX
	XORQ DX, AX
	IMULQ R8, AX
	INCQ SI
	DECQ CX
	JMP hash_loop
hash_done:
	MOVQ AX, ret+16(FP)
	RET
