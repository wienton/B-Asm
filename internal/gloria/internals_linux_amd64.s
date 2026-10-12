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

#include "textflag.h"

TEXT ·internalsSyscall6(SB),NOSPLIT,$0-64
	MOVQ number+0(FP), AX
	MOVQ arg1+8(FP), DI
	MOVQ arg2+16(FP), SI
	MOVQ arg3+24(FP), DX
	MOVQ arg4+32(FP), R10
	MOVQ arg5+40(FP), R8
	MOVQ arg6+48(FP), R9
	SYSCALL
	MOVQ AX, ret+56(FP)
	RET
